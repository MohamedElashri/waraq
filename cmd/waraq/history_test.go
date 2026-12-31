package main

import (
	"path/filepath"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkReadingHistory(t *testing.T) {
	t.Helper()
	checkVisitScope(t)
	checkReadingLists(t)
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	feed := strings.Repeat("<p>Feed version.</p>", 80)
	full := strings.Repeat("<p>Extended version.</p>", 100)
	const original = "https://example.org/a"
	lib, err := db.Import(t.Context(), "https://example.invalid", "reader", []freshrss.Subscription{{ID: "news", Title: "News"}}, []store.Article{
		{ID: "a", FeedID: "news", Title: "First", HTML: feed, URL: original, Published: 3},
		{ID: "b", FeedID: "news", Title: "Second", HTML: feed, Published: 2},
		{ID: "c", FeedID: "news", Title: "Third", HTML: feed, Published: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.SaveReader(t.Context(), lib.ID, "a", original, full, "Extended version"); err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	start := func() *shell {
		t.Helper()
		saved, e := db.Restore(t.Context())
		if e != nil {
			t.Fatal(e)
		}
		w := newShell(nil, func(*qt.QUrl) bool { t.Fatal("unexpected external link"); return false })
		w.db = db
		w.showLibrary(saved)
		qt.QCoreApplication_ProcessEvents()
		if w.back.IsEnabled() || w.forward.IsEnabled() {
			t.Fatal("history crossed sessions")
		}
		return w
	}
	s := start()
	defer s.Delete()
	key := func(k qt.Key) {
		t.Helper()
		evt := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(k), qt.AltModifier)
		defer evt.Delete()
		qt.QCoreApplication_SendEvent(qt.QApplication_FocusWidget().QObject, evt.QEvent)
		qt.QCoreApplication_ProcessEvents()
	}
	bar := s.view.VerticalScrollBar()
	s.selectScope("unread")
	s.search.SetText("first")
	s.selectRow(0)
	if s.list.Item(0).IsHidden() || s.list.CurrentRow() != 0 || s.current.read || s.back.IsEnabled() {
		t.Fatal("opening the first article recorded a preview")
	}
	// Exercise history with the same pending-changes footer on both visits.
	s.read.Click()
	if !s.current.read || s.list.Item(0).IsHidden() {
		t.Fatal("manual read lost the active story")
	}
	bar.SetValue(165)
	s.full.toggle.Trigger()
	bar.SetValue(340)
	s.search.Clear()
	s.tree.SetCurrentItem(s.filters[0].node)
	s.selectRow(1)
	s.selectRow(1)
	s.read.Click()
	s.read.Click()
	bar.SetValue(212)
	s.view.SetFocus()
	qt.QCoreApplication_ProcessEvents()
	key(qt.Key_Left)
	if s.current.id != "a" || !s.current.read || !s.full.page.on || bar.Value() != 340 || s.filters[s.active].key != "unread" || s.search.Text() != "first" || s.list.CurrentRow() != 0 || s.list.Item(0).IsHidden() || s.back.IsEnabled() || !s.forward.IsEnabled() {
		t.Fatalf("Back lost visit: id=%s mode=%v offset=%d search=%q", s.current.id, s.full.page.on, bar.Value(), s.search.Text())
	}
	s.openArticleFind()
	s.find.entry.SetText("Extended")
	key(qt.Key_Right)
	if s.current.id != "b" || s.current.read || bar.Value() != 212 || s.find.bar.IsVisible() || s.search.Text() != "" || s.forward.IsEnabled() {
		t.Fatalf("Forward lost article, flags or position: id=%s read=%v offset=%d", s.current.id, s.current.read, bar.Value())
	}
	// Reordering a snapshot must preserve unsaved offsets and visit identity.
	items := append([]article(nil), s.items...)
	items[0], items[2] = items[2], items[0]
	s.load(items)
	s.back.Trigger()
	if s.current.id != "a" || !s.full.page.on {
		t.Fatal("history relied on row numbers")
	}
	bar.SetValue(341)
	s.full.toggle.Trigger()
	if bar.Value() != 165 {
		t.Fatalf("feed offset = %d, want 165", bar.Value())
	}
	s.search.Clear()
	s.tree.SetCurrentItem(s.filters[0].node)
	s.selectRow(0)
	if s.current.id != "c" || s.forward.IsEnabled() {
		t.Fatal("opening a new article retained the forward branch")
	}
	s.search.SetText("second")
	if s.current.id != "b" || s.current.read || bar.Value() != 212 {
		t.Fatal("filter preview lost position or marked article read")
	}
	s.back.Trigger()
	if s.current.id != "c" || s.search.Text() != "" || s.forward.IsEnabled() {
		t.Fatal("preview was added to history")
	}
	s.openArticleFind()
	qt.QCoreApplication_ProcessEvents()
	bar.SetValue(220)
	if !s.Close() {
		t.Fatal("close failed")
	}
	restored := start()
	defer restored.Delete()
	if restored.current.id != "c" || restored.view.VerticalScrollBar().Value() != 220 || restored.find.bar.IsVisible() {
		t.Fatalf("closing with an open find bar changed the restored position: got %d saved %+v restored range %d, viewport %d, footer %d", restored.view.VerticalScrollBar().Value(), restored.position(), restored.articleRange(), restored.view.Viewport().Height(), restored.StatusBar().Height())
	}
	restored.selectRow(0)
	bar = restored.view.VerticalScrollBar()
	if restored.current.id != "a" || bar.Value() != 165 {
		t.Fatalf("feed position after restart: %d", bar.Value())
	}
	restored.full.toggle.Trigger()
	if bar.Value() != 341 {
		t.Fatalf("reader position after restart: %d", bar.Value())
	}
	// Qt can still report an estimated scrollbar maximum for a long story.
	// Compare the visible offset against the laid-out document on each visit.
	scrollable := func() float64 {
		return restored.view.Document().Size().Height() - float64(restored.view.Viewport().Height())
	}
	maxBefore := scrollable()
	restored.selectRow(1)
	if bar.Value() != 212 {
		t.Fatalf("second position after restart: %d", bar.Value())
	}
	restored.zoom(1)
	restored.back.Trigger()
	want := int(341 * scrollable() / maxBefore)
	if bar.Value() < want-1 || bar.Value() > want+1 {
		t.Fatalf("reflow position %d, want about %d", bar.Value(), want)
	}
	// URL changes discard the extracted version, never its feed position.
	updated := append([]article(nil), restored.items...)
	updated[0].original, updated[0].readerHTML, updated[0].readerText = original+"/new", "", ""
	updated[0].positions.Reader = store.Position{}
	restored.load(updated[:1])
	if restored.full.page.on || restored.position().Scroll != 165 || restored.forward.IsEnabled() || restored.back.IsEnabled() {
		t.Fatal("URL change or eviction restored stale reader or history")
	}
	restored.accountAction()
	if restored.back.IsEnabled() || restored.forward.IsEnabled() || len(restored.history.visits) != 0 || len(restored.positions) != 0 {
		t.Fatal("disconnect retained navigation state")
	}
	restored.Close()
}

func checkVisitScope(t *testing.T) {
	s := newShell(demoLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	qt.QCoreApplication_ProcessEvents()
	s.selectRow(1)
	s.search.SetText("waterline")
	if !s.back.IsEnabled() || len(s.history.visits) != 1 {
		t.Fatal("a search preview of the same article should allow Back without adding a visit")
	}
	s.back.Trigger()
	if s.search.Text() != "" || s.current.id != "lake" || s.back.IsEnabled() {
		t.Fatal("Back did not restore the original timeline")
	}
	s.selectScope("feed:Field Notes")
	s.update(false)
	s.selectRow(1)
	s.selectRow(1)
	if len(s.history.visits) != 2 {
		t.Fatal("an explicit open in another feed should add exactly one visit")
	}
	folder := s.tree.CurrentItem().Parent()
	s.back.Trigger()
	folder.SetExpanded(false)
	s.tree.SetFocus()
	s.forward.Trigger()
	qt.QCoreApplication_ProcessEvents()
	if !folder.IsExpanded() || s.tree.CurrentItem().Text(0) != "Field Notes" || !s.view.HasFocus() {
		t.Fatal("Forward should reveal the feed and activate article shortcuts")
	}
	s.Close()
}

func checkReadingLists(t *testing.T) {
	s := newShell([]article{{id: "first", name: "Long article", read: true, html: strings.Repeat("<p>Long</p>", 80)}, {id: "second", name: "Unread"}}, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	qt.QCoreApplication_ProcessEvents()
	s.view.VerticalScrollBar().SetValue(133)
	s.readLater.Trigger()
	s.goToScope("continue")
	if s.bulk.matches != 1 || s.current.id != "first" || s.view.VerticalScrollBar().Value() != 133 {
		t.Fatal("partial read missing")
	}
	s.view.VerticalScrollBar().SetValue(s.view.VerticalScrollBar().Maximum())
	s.goToScope("later")
	if s.current.id != "first" || s.current.starred || !s.current.read {
		t.Fatal("local reading list changed flags")
	}
	s.goToScope("continue")
	if s.bulk.matches != 0 {
		t.Fatal("finished article still listed")
	}
	s.Close()
}
