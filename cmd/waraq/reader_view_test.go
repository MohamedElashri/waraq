package main

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkReaderView(t *testing.T) {
	checkOfflinePreparation(t)
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	const original = "https://example.org/article"
	const summary = "Short feed version"
	lib, err := db.Import(t.Context(), "https://example.invalid", "reader", nil, []store.Article{
		{ID: "first", FeedID: "news", Feed: "Journal", Published: 3, URL: original, HTML: summary, Text: summary},
		{ID: "second", FeedID: "notes", Feed: "Journal", Published: 2, URL: original + "/2", HTML: "Another article", Read: true},
		{ID: "third", FeedID: "notes", Feed: "Journal", Published: 1, URL: "http://example.org/story", HTML: "HTTP", Read: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	if err = db.SetReaderFeed(lib.ID, "notes", true); err != nil {
		t.Fatal(err)
	}
	restore := func() store.Library {
		t.Helper()
		saved, e := db.Restore(t.Context())
		if e != nil {
			t.Fatal(e)
		}
		return saved
	}
	var calls, images atomic.Int32
	page := []byte("<article>" + strings.Repeat("<p>Walking through the arboretum at dawn, we recorded the first bird calls of the morning. The paths were still wet from the rain.</p>", 25) + `<img src="/bird.png" alt="Robin"></article>`)
	s := newShell(nil, func(*qt.QUrl) bool { t.Fatal("unexpected browser request"); return false })
	defer s.Delete()
	s.db = db
	u := &s.full
	u.fetch = func(_ context.Context, url string) ([]byte, error) {
		if url != original || calls.Add(1) == 1 {
			return nil, context.DeadlineExceeded
		}
		return page, nil
	}
	s.pictures.fetch = func(context.Context, string) ([]byte, error) { images.Add(1); return nil, context.Canceled }
	wait := func() {
		t.Helper()
		waitForGUI(t, func() bool { return u.page.cancel == nil && s.pictures.page.cancel == nil })
		qt.QCoreApplication_ProcessEvents()
	}
	s.showLibrary(restore())
	wait()
	if u.toggle.IsEnabled() || calls.Load() != 0 {
		t.Fatal("uncached page available offline")
	}
	s.session.client = &freshrss.Client{}
	s.runNext()
	u.prefer.Trigger()
	qt.QCoreApplication_ProcessEvents()
	prompt := qt.QApplication_ActiveModalWidget()
	if prompt == nil || prompt.WindowTitle() != "Reader View" || u.prefer.IsChecked() {
		t.Fatal("missing confirmation for automatic requests")
	}
	prompt.Close()
	qt.QCoreApplication_ProcessEvents()
	if restore().ReaderFeeds["news"] || calls.Load() != 0 {
		t.Fatal("cancelled preference took effect")
	}
	s.ActivateWindow()
	s.view.SetFocus()
	qt.QCoreApplication_ProcessEvents()
	key := qt.NewQKeyEvent3(qt.QEvent__KeyPress, int(qt.Key_R), qt.ControlModifier|qt.ShiftModifier, "R")
	defer key.Delete()
	qt.QCoreApplication_SendEvent(s.view.QObject, key.QEvent)
	wait()
	if !u.page.failed || u.toggle.IsChecked() || !strings.Contains(s.view.ToPlainText(), summary) || calls.Load() != 1 {
		t.Fatal("failed page request lost the feed or retry")
	}
	u.toggle.Trigger()
	wait()
	if !u.toggle.IsChecked() || calls.Load() != 2 || images.Load() != 0 || s.current.read || !strings.Contains(s.view.ToPlainText(), "[Robin]") || strings.Contains(s.view.ToPlainText(), summary) {
		t.Fatal("Reader View did not preserve image or read policy")
	}
	if s.StatusBar().CurrentMessage() != "" || !strings.Contains(u.toggle.ToolTip(), "Saved for offline") {
		t.Fatal("successful extraction should report the saved copy on the Reader View action")
	}
	bar := s.view.VerticalScrollBar()
	bar.SetValue(100)
	u.toggle.Trigger()
	if !strings.Contains(s.view.ToPlainText(), summary) || len(s.pictures.page.urls) != 0 {
		t.Fatal("feed version lost")
	}
	u.toggle.Trigger()
	wait()
	if calls.Load() != 2 || bar.Value() != 100 {
		t.Fatal("switching versions lost position or fetched again")
	}
	if !s.saveView(false) {
		t.Fatal("saving Reader View")
	}
	s.session.client = nil
	s.showLibrary(restore())
	wait()
	if !u.toggle.IsChecked() || s.session.client != nil || bar.Value() != 100 {
		t.Fatal("reader was not restored offline")
	}
	u.toggle.Trigger()
	s.search.SetText("ARBORETUM")
	wait()
	if s.list.Item(0).IsHidden() || !s.list.Item(1).IsHidden() || !strings.Contains(s.view.ToPlainText(), "arboretum") || s.current.read || calls.Load() != 2 {
		t.Fatal("search did not preview cached article text offline")
	}
	s.search.Clear()
	s.session.client = &freshrss.Client{}
	s.previewRow(2)
	if u.toggle.IsEnabled() {
		t.Fatal("offered HTTP page")
	}
	s.previewRow(1)
	if !u.prefer.IsChecked() || u.page.cancel != nil || s.pictures.trust.IsChecked() {
		t.Fatal("preview fetched a preferred page or inherited image permission")
	}
	awaitSignal := func(signal <-chan struct{}) {
		t.Helper()
		waitForGUI(t, func() bool {
			select {
			case <-signal:
				return true
			default:
				return false
			}
		})
	}
	started, cancelled := make(chan struct{}), make(chan struct{})
	u.fetch = func(ctx context.Context, _ string) ([]byte, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return page, nil
	}
	s.selectRow(1)
	awaitSignal(started)
	s.previewRow(0)
	awaitSignal(cancelled)
	if u.prefer.IsChecked() || u.page.on || !strings.Contains(s.view.ToPlainText(), summary) {
		t.Fatal("stale request changed preview")
	}
	s.previewRow(1)
	started, cancelled = make(chan struct{}), make(chan struct{})
	u.toggle.Trigger()
	awaitSignal(started)
	u.toggle.Trigger()
	awaitSignal(cancelled)
	if u.toggle.IsChecked() || !strings.Contains(s.view.ToPlainText(), "Another article") {
		t.Fatal("manual stop lost feed")
	}
	u.fetch = func(_ context.Context, _ string) ([]byte, error) { calls.Add(1); return page, nil }
	s.session.failure = freshrss.ErrAuth
	s.selectRow(1)
	wait()
	if calls.Load() != 2 || u.toggle.IsEnabled() {
		t.Fatal("expired session started a request")
	}
	s.session.failure = nil
	s.selectRow(1)
	wait()
	if calls.Load() != 3 || !u.page.on || images.Load() != 0 {
		t.Fatal("explicit open did not load preferred reader")
	}
	u.prefer.Trigger()
	if u.prefer.IsChecked() || restore().ReaderFeeds["notes"] {
		t.Fatal("preference not revoked")
	}
	s.Close()
}

func checkOfflinePreparation(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), "https://example.invalid", "reader", nil, []store.Article{
		{ID: "a", Published: 3, URL: "https://example.org/a"}, {ID: "b", Published: 2, URL: "https://example.org/b"}, {ID: "c", Published: 1, URL: "http://example.org/c"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	var calls atomic.Int32
	s.full.fetch = func(_ context.Context, url string) ([]byte, error) {
		calls.Add(1)
		if strings.HasSuffix(url, "b") {
			return nil, context.DeadlineExceeded
		}
		return []byte("<article>" + strings.Repeat("<p>Offline preparation saves the text so we can enjoy this article again without a connection.</p>", 25) + "</article>"), nil
	}
	s.db = db
	s.showLibrary(lib)
	if s.full.prepare.IsEnabled() {
		t.Fatal("offline requests enabled")
	}
	s.session.client = &freshrss.Client{}
	s.runNext()
	s.list.SelectAll()
	s.full.prepare.Trigger()
	qt.QCoreApplication_ProcessEvents()
	box := qt.QApplication_ActiveModalWidget()
	if box == nil || calls.Load() != 0 {
		t.Fatal("missing permission")
	}
	box.Close()
	qt.QCoreApplication_ProcessEvents()
	targets := s.offlineTargets()
	if len(targets) != 2 || calls.Load() != 0 {
		t.Fatal("canceled confirmation or URL filtering failed")
	}
	s.startPreparation(targets)
	waitForGUI(t, func() bool { return s.full.batch == nil })
	saved, err := db.Restore(t.Context())
	if err != nil || calls.Load() != 2 || saved.Articles[0].ReaderText == "" || saved.Articles[1].ReaderText != "" || len(s.offlineTargets()) != 1 || s.current.read || s.full.page.on {
		t.Fatal("offline batch changed the preview or lost partial success")
	}
	s.Close()
}
