package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkImages(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	const src = "https://example.org/photo.png"
	const body = `<p>First</p><p><img src="/photo.png" alt="Photo"></p><img src="/photo.png" alt="Duplicate"><img src="file:///tmp/no" alt="Local">`
	lib, err := db.Import(t.Context(), "https://example.invalid", "reader", nil, []store.Article{
		{ID: "first", FeedID: "f", Feed: "Journal", Published: 3, URL: "https://example.org/post", HTML: body},
		{ID: "other", FeedID: "g", Feed: "Journal", Published: 2, HTML: `<img src="https://example.org/other.png">`},
		{ID: "plain", FeedID: "f", Published: 1, HTML: "No images"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1200, 400))); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { t.Fatal("internal link escaped the reader"); return false })
	defer s.Delete()
	s.db = db
	u := &s.pictures
	u.fetch = func(ctx context.Context, raw string) ([]byte, error) {
		calls.Add(1)
		if raw != src {
			return nil, context.Canceled
		}
		return data.Bytes(), nil
	}
	s.showLibrary(lib)
	wait := func() {
		t.Helper()
		waitForGUI(t, func() bool { return u.page.cancel == nil && !u.clearing })
		qt.QCoreApplication_ProcessEvents()
	}
	wait()
	if !u.load.IsEnabled() || !u.button.IsVisible() || calls.Load() != 0 || len(u.page.urls) != 1 || !strings.Contains(s.view.ToPlainText(), "[Photo]") {
		t.Fatal("expected blocked images without requests")
	}
	if !s.tools.bar.IsAncestorOf(u.button.QWidget) || u.button.AccessibleName() != "Load Images" ||
		!u.button.IsEnabled() || !strings.Contains(u.button.ToolTip(), "IP address") || !strings.Contains(u.button.ToolTip(), "Ctrl+I") {
		t.Fatal("missing contextual toolbar action, privacy notice or shortcut")
	}
	s.Resize(850, 590)
	qt.QCoreApplication_ProcessEvents()
	if !u.button.IsVisible() || !s.tools.menu.IsVisible() || !s.search.IsVisible() {
		t.Fatal("narrow window lost pinned commands")
	}
	s.workspace.HiddenToolbarControls = []string{"images"}
	s.fitToolbar()
	qt.QCoreApplication_ProcessEvents()
	if u.button.IsVisible() || !u.load.IsEnabled() {
		t.Fatal("hiding the image button should keep its shortcut available")
	}
	height := s.view.Height()
	s.view.SetFocus()
	qt.QCoreApplication_ProcessEvents()
	key := qt.NewQKeyEvent3(qt.QEvent__KeyPress, int(qt.Key_I), qt.ControlModifier, "i")
	defer key.Delete()
	qt.QCoreApplication_SendEvent(s.view.QObject, key.QEvent)
	wait()
	if s.view.Height() != height {
		t.Fatal("loading images changed the reader pane height")
	}
	if calls.Load() != 1 || len(u.page.loaded) != 1 || !strings.Contains(s.view.ToPlainText(), "[Local]") ||
		strings.Count(s.view.ToPlainText(), "\ufffc") != 2 || s.current.read || u.button.IsVisible() || s.view.HorizontalScrollBar().Maximum() != 0 {
		t.Fatalf("unexpected result after explicit load: %d calls, text %q", calls.Load(), s.view.ToPlainText())
	}
	resource := qt.NewQUrl3("waraq-image:0")
	defer resource.Delete()
	loaded := func() bool {
		return s.view.Document().Resource(int(qt.QTextDocument__ImageResource), resource).IsValid()
	}
	if !loaded() {
		t.Fatal("missing local document resource")
	}
	s.view.AnchorClicked(resource)
	qt.QCoreApplication_ProcessEvents()
	dialog := qt.QApplication_ActiveModalWidget()
	if dialog == nil || dialog.WindowTitle() != "Article Image" {
		t.Fatal("missing image viewer")
	}
	dialog.Close()
	qt.QCoreApplication_ProcessEvents()
	s.previewRow(2)
	if loaded() || u.load.IsEnabled() || u.button.IsVisible() {
		t.Fatal("navigation retained stale image or controls")
	}
	s.previewRow(0)
	wait()
	if calls.Load() != 1 || !loaded() {
		t.Fatal("missing offline cache hit")
	}
	s.clearImages()
	wait()
	if loaded() || !u.load.IsEnabled() || len(u.page.urls) != 1 || calls.Load() != 1 {
		t.Fatal("cache clear reloaded or kept image")
	}
	if err := db.SetImageFeed(lib.ID, "f", true); err != nil {
		t.Fatal(err)
	}
	restored, err := db.Restore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.showLibrary(restored)
	wait()
	if calls.Load() != 1 || !u.trust.IsChecked() || loaded() {
		t.Fatal("offline startup must not fetch trusted images")
	}
	s.session.client = &freshrss.Client{}
	s.session.failure = freshrss.ErrAuth
	s.previewRow(2)
	s.previewRow(0)
	wait()
	if calls.Load() != 1 || loaded() {
		t.Fatal("automatic fetch with expired session")
	}
	s.session.failure = nil
	s.previewRow(1)
	wait()
	if calls.Load() != 1 || u.trust.IsChecked() {
		t.Fatal("permission leaked to another feed with same title")
	}
	u.load.Trigger()
	wait()
	if !u.page.failed || !u.load.IsEnabled() || !u.button.IsEnabled() || u.button.AccessibleName() != "Retry Images" || calls.Load() != 2 {
		t.Fatal("failed transfer did not offer retry")
	}
	s.previewRow(0)
	wait()
	if calls.Load() != 3 || !loaded() || s.current.read {
		t.Fatal("trusted connected preview should load without marking read")
	}
	u.trust.Trigger()
	if u.trust.IsChecked() {
		t.Fatal("permission not revoked")
	}
	s.clearImages()
	wait()
	s.previewRow(1)
	s.previewRow(0)
	wait()
	if calls.Load() != 3 || loaded() {
		t.Fatal("automatic fetch after revocation")
	}
	started, cancelled := make(chan struct{}), make(chan struct{})
	u.fetch = func(ctx context.Context, _ string) ([]byte, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return data.Bytes(), nil
	}
	u.load.Trigger()
	waitForGUI(t, func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	})
	if !u.button.IsVisible() || u.button.AccessibleName() != "Stop Loading Images" || u.button.Text() != "Stop" {
		t.Fatal("missing stop action during download")
	}
	s.previewRow(2)
	waitForGUI(t, func() bool {
		select {
		case <-cancelled:
			return true
		default:
			return false
		}
	})
	if s.current.id != "plain" || loaded() || len(u.page.loaded) != 0 {
		t.Fatal("late image changed a different article")
	}
	s.Close()
}
