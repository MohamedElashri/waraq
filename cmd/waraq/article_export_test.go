package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkArticleExport(t *testing.T) {
	t.Helper()
	const endpoint = "https://example.invalid"
	const original = "https://news.example/article"
	const title = "Field notes & terrain"
	const short = `<p>Feed version</p><img src="/saved.png" alt="Cached chart"><img src="/private.png" alt="Private chart">`
	const full = `<p>Reader version</p><img src="/saved.png" alt="Cached chart">`
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), endpoint, "reader", []freshrss.Subscription{{ID: "news", Title: "Journal"}}, []store.Article{
		{ID: "first", Title: title, FeedID: "news", Published: 3, URL: original, HTML: short, Author: "Ada"},
		{ID: "second", Title: "Another article", FeedID: "news", Published: 2, HTML: "Another body"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveReader(t.Context(), lib.ID, "first", original, full, "Reader version"); err != nil {
		t.Fatal(err)
	}
	other, err := db.Import(t.Context(), endpoint, "other", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	lib, err = db.Restore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveImage(t.Context(), other.ID, "https://news.example/private.png", imageData.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveImage(t.Context(), lib.ID, "https://news.example/saved.png", imageData.Bytes()); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { t.Fatal("article export opened a URL"); return false })
	defer s.Delete()
	s.db = db
	var downloads atomic.Int32
	blocked := func(context.Context, string) ([]byte, error) {
		downloads.Add(1)
		return nil, context.Canceled
	}
	s.pictures.fetch, s.full.fetch = blocked, blocked
	s.connected(&session{initial: lib})
	defer s.Close()
	if s.current == nil || s.current.name != title || !s.saveArticle.IsEnabled() || s.full.page.on {
		t.Fatal("first feed article should be offered for saving")
	}
	open := func(dir string) (*qt.QFileDialog, string) {
		t.Helper()
		s.saveArticle.Trigger()
		qt.QCoreApplication_ProcessEvents()
		modal := qt.QApplication_ActiveModalWidget()
		if modal == nil || !modal.Inherits("QFileDialog") {
			t.Fatal("Save Article as HTML should open the native save dialog")
		}
		files := qt.UnsafeNewQFileDialog(modal.UnsafePointer())
		files.SetDirectory(dir)
		path := filepath.Join(dir, title+".html")
		if selected := files.SelectedFiles(); files.AcceptMode() != qt.QFileDialog__AcceptSave || files.DefaultSuffix() != "html" ||
			len(selected) != 1 || selected[0] != path {
			t.Fatal("save dialog should default to the displayed article's HTML filename")
		}
		return files, path
	}
	files, path := open(t.TempDir())
	files.Reject()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceling the save dialog should leave no file, got %v", err)
	}
	checkSaved := func(files *qt.QFileDialog, path, body string) string {
		t.Helper()
		files.Accept()
		waitForGUI(t, func() bool { return s.StatusBar().CurrentMessage() == "Article saved as HTML." })
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		saved := string(data)
		if !strings.Contains(saved, body) || !strings.Contains(saved, `Field notes &amp; terrain`) ||
			!strings.Contains(saved, `>Journal</a>`) || !strings.Contains(saved, "By Ada") ||
			strings.Count(saved, "data:image/png;base64,") != 1 || downloads.Load() != 0 {
			t.Fatal("saved article lost its view or metadata, or looked beyond the active account's local image cache")
		}
		_, encoded, _ := strings.Cut(saved, "data:image/png;base64,")
		encoded, _, _ = strings.Cut(encoded, `"`)
		pic, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)))
		if err != nil || pic.Bounds().Size() != image.Pt(2, 3) {
			t.Fatalf("saved image lost its valid PNG data: %v", err)
		}
		return saved
	}
	files, path = open(t.TempDir())
	if saved := checkSaved(files, path, "Feed version"); !strings.Contains(saved, "[Private chart]") || strings.Contains(saved, "Reader version") {
		t.Fatal("feed export did not preserve the feed version and missing-image description")
	}
	s.full.toggle.Trigger()
	if !s.full.page.on {
		t.Fatal("expected cached Reader View to be displayed")
	}
	files, path = open(t.TempDir())
	s.previewRow(1)
	if saved := checkSaved(files, path, "Reader version"); strings.Contains(saved, "Feed version") || strings.Contains(saved, "Another body") {
		t.Fatal("changing the reader after opening save must preserve the original Reader View snapshot")
	}
	s.previewRow(0)
	files, path = open(t.TempDir())
	s.connected(&session{initial: other})
	files.Accept()
	qt.QCoreApplication_ProcessEvents()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) || s.saveArticle.IsEnabled() ||
		s.StatusBar().CurrentMessage() != "The account changed. Open the save dialog again." {
		t.Fatal("changing accounts should discard the old save request")
	}
}

func TestArticleExportFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing.html")
	if err := os.WriteFile(path, []byte("previous content"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := writeArticleHTML(ctx, path, "new content"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled save, got %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "previous content" {
		t.Fatalf("canceled save changed the existing file: %v", err)
	}
	if err := writeArticleHTML(t.Context(), filepath.Join(dir, "missing", "new.html"), "new content"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid file location failed without a useful error: %v", err)
	}
}
