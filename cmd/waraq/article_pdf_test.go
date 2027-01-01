package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkArticlePDF(t *testing.T) {
	t.Helper()
	const title = "Coastal r\u00e9sum\u00e9"
	const original = "https://journal.example/coast"
	const intro = "<p>Reader View includes Unicode: Z\u00fcrich, na\u00efve, and \u0627\u0644\u0633\u0627\u062d\u0644.</p>"
	const paragraph = "The field team repeated the measurements at sunset. Each observation was recorded on a separate line and checked against the previous readings."
	full := intro + `<img src="/map.png" alt="Survey map"><a href="https://references.example/methods">Field methods</a>` +
		`<img src="https://assets.example/missing.png" alt="Missing chart"><script>HiddenScript</script>` +
		strings.Repeat("<p>"+paragraph+"</p>", 100) + "<p>Last paragraph of the survey report.</p>"
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), "https://example.invalid", "reader", []freshrss.Subscription{{ID: "survey", Title: "Coast Journal"}}, []store.Article{
		{ID: "coast", Title: title, FeedID: "survey", Published: 100, URL: original, HTML: "Feed excerpt only", Author: "Ada"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveReader(t.Context(), lib.ID, "coast", original, full, "Survey report"); err != nil {
		t.Fatal(err)
	}
	if err := db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	lib, err = db.Restore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	mapImage := image.NewRGBA(image.Rect(0, 0, 1200, 600))
	draw.Draw(mapImage, mapImage.Bounds(), &image.Uniform{C: color.RGBA{R: 30, G: 90, B: 125, A: 255}}, image.Point{}, draw.Src)
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, mapImage); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveImage(t.Context(), lib.ID, "https://journal.example/map.png", imageData.Bytes()); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { t.Fatal("PDF export opened an external URL"); return false })
	defer s.Delete()
	if s.saveArticlePDF.IsEnabled() {
		t.Fatal("PDF export should be disabled without an article")
	}
	s.db = db
	var requests atomic.Int32
	blocked := func(context.Context, string) ([]byte, error) {
		requests.Add(1)
		return nil, context.Canceled
	}
	s.pictures.fetch, s.full.fetch = blocked, blocked
	s.connected(&session{initial: lib})
	defer s.Close()
	appearance := defaultAppearance()
	appearance.Theme = "Dark"
	s.applyAppearance(appearance)
	s.full.toggle.Trigger()
	if !s.saveArticlePDF.IsEnabled() || !s.full.page.on {
		t.Fatal("PDF export should be available for the displayed Reader View")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, title+".pdf")
	open := func() *qt.QFileDialog {
		t.Helper()
		s.saveArticlePDF.Trigger()
		qt.QCoreApplication_ProcessEvents()
		modal := qt.QApplication_ActiveModalWidget()
		if modal == nil || !modal.Inherits("QFileDialog") || modal.WindowTitle() != "Save Article as PDF" {
			t.Fatal("PDF export should open the native save dialog")
		}
		dialog := qt.UnsafeNewQFileDialog(modal.UnsafePointer())
		dialog.SetDirectory(dir)
		if files := dialog.SelectedFiles(); dialog.DefaultSuffix() != "pdf" || len(files) != 1 || files[0] != path {
			t.Fatal("save dialog should default to the displayed article's PDF filename")
		}
		return dialog
	}
	open().Reject()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("canceling PDF export should leave no file")
	}
	open().Accept()
	waitForGUI(t, func() bool { return s.StatusBar().CurrentMessage() == "Article saved as PDF." })
	pdf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	page := regexp.MustCompile(`/Type\s*/Page\b`)
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(pdf), []byte("%%EOF")) || len(page.FindAllIndex(pdf, 2)) != 2 {
		t.Fatal("native export should write a complete, multi-page PDF")
	}
	if requests.Load() != 0 || !bytes.Contains(pdf, []byte("/Subtype /Image")) ||
		!bytes.Contains(pdf, []byte("https://references.example/methods")) || bytes.Contains(pdf, []byte("assets.example")) {
		t.Fatal("PDF should include cached pictures and vetted links without fetching remote assets")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := saveArticlePDF(ctx, path, *s.current, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled PDF export returned %v", err)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, pdf) {
		t.Fatal("canceled PDF export changed the existing file")
	}
}
