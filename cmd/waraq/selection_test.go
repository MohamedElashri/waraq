package main

import (
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkSelection(t *testing.T) {
	t.Helper()
	checkTimelineFocus(t)
	checkProtectedRanges(t)
	items := sampleLibrary()
	for _, i := range []int{0, 2, 3} {
		items[i].text += " probe"
	}
	s := newShell(items, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	key := func(k qt.Key, mod qt.KeyboardModifier) {
		e := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(k), mod)
		defer e.Delete()
		qt.QCoreApplication_SendEvent(qt.QApplication_FocusWidget().QObject, e.QEvent)
		events()
	}
	b := &s.bulk
	s.search.SetText("probe")
	s.list.SetFocus()
	key(qt.Key_Down, qt.ShiftModifier)
	if s.total.Text() != "2 selected" || s.items[0].read || s.items[2].read || len(s.history.visits) > 0 || !b.star.IsEnabled() || !b.unstar.IsEnabled() {
		t.Fatalf("range should include two unread articles with mixed stars: %v", b.selected)
	}
	key(qt.Key_A, qt.ControlModifier)
	if !b.selected["offline"] || !b.selected["paging"] || !b.selected["arabic"] || len(b.selected) != 3 || !b.read.IsEnabled() || !b.unreadAction.IsEnabled() {
		t.Fatalf("select all escaped filtered timeline or lost mixed states: %v", b.selected)
	}
	key(qt.Key_F10, qt.ShiftModifier)
	if !b.menu.IsVisible() || len(b.selected) != 3 {
		t.Fatal("opening selection menu changed the target")
	}
	b.menu.Close()
	events()
	s.list.SetFocus()
	key(qt.Key_S, qt.NoModifier)
	if !s.items[0].starred || s.items[1].starred || !s.items[2].starred || !s.items[3].starred || len(b.stack) != 1 || len(b.stack[0].ids) != 2 || !b.undo.IsVisible() {
		t.Fatal("Star should affect only unstarred matches as one undo step")
	}
	key(qt.Key_M, qt.NoModifier)
	if !s.items[0].read || !s.items[2].read || !s.items[3].read || s.items[1].read || b.markAll.IsEnabled() || s.read.Text() != "Mark Unread" {
		t.Fatal("Mark Read did not follow selection or update actions")
	}
	s.refresh.Click()
	timelineAction(t, s, "Oldest First").Trigger()
	if len(s.list.SelectedItems()) != 3 || !b.selected["paging"] || !b.selected["offline"] || !b.selected["arabic"] {
		t.Fatal("selection did not survive refresh and reorder")
	}
	key(qt.Key_Escape, qt.NoModifier)
	if len(b.selected) != 0 || s.search.Text() != "probe" || len(s.list.SelectedItems()) != 1 {
		t.Fatal("Escape should leave group before clearing search")
	}
	key(qt.Key_Z, qt.ControlModifier)
	b.undo.Click()
	for _, a := range s.items {
		switch a.id {
		case "offline", "paging", "arabic":
			if a.read != (a.id == "arabic") || a.starred != (a.id == "paging") {
				t.Fatalf("undo lost mixed flags for %s", a.id)
			}
		}
	}
	if len(b.stack) != 0 || b.undo.IsVisible() {
		t.Fatal("undo history should be empty")
	}
	s.unreadOnly.Click()
	b.selectAll.Trigger()
	b.markAll.Trigger()
	if s.empty.IsVisible() || b.matches != 1 || b.markAll.IsEnabled() || s.current == nil || !s.current.read || len(b.stack) != 1 || len(b.stack[0].ids) != 2 {
		t.Fatal("Mark All Read should preserve the reader and affect only unread matches")
	}
	if b.read.IsEnabled() || !b.unreadAction.IsEnabled() || !b.selectAll.IsEnabled() || len(b.selected) > 0 || len(s.list.SelectedItems()) != 1 {
		t.Fatal("only the current read article should remain selected")
	}
	s.search.SetText("absent")
	if !s.empty.IsVisible() || b.read.IsEnabled() || b.unreadAction.IsEnabled() || b.star.IsEnabled() || b.selectAll.IsEnabled() || len(b.selected) > 0 {
		t.Fatal("empty results kept selection commands enabled")
	}
	s.search.SetText("probe")
	b.undo.Click()
	if b.unread != 2 || s.empty.IsVisible() || s.current.read {
		t.Fatal("undo did not restore filtered rows")
	}
	s.unreadOnly.Click()
	s.search.Clear()
	s.selectRow(0)
	if len(b.stack) != 0 {
		t.Fatal("opening an article added an undo step")
	}
	s.star.Click()
	s.search.SetFocus()
	s.search.Insert("sample")
	key(qt.Key_A, qt.ControlModifier)
	if s.search.SelectedText() != "sample" || len(b.selected) > 0 {
		t.Fatal("Ctrl+A stole text selection")
	}
	key(qt.Key_Z, qt.ControlModifier)
	if s.search.Text() != "" || len(b.stack) != 1 {
		t.Fatal("Ctrl+Z stole text undo")
	}
	for range 21 {
		s.star.Click()
	}
	if len(b.stack) != 20 {
		t.Fatal("undo history not bounded")
	}
	s.Close()
}

func checkTimelineFocus(t *testing.T) {
	s := newShell(demoLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	s.list.SetFocus()
	qt.QCoreApplication_ProcessEvents()
	key := func(k qt.Key, mod qt.KeyboardModifier) {
		e := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(k), mod)
		defer e.Delete()
		qt.QCoreApplication_SendEvent(s.list.QObject, e.QEvent)
		qt.QCoreApplication_ProcessEvents()
	}
	key(qt.Key_Down, qt.ShiftModifier)
	key(qt.Key_Down, qt.ShiftModifier)
	key(qt.Key_Down, qt.NoModifier)
	if s.current.id != "arabic" || s.items[1].read || len(s.bulk.selected) != 0 {
		t.Fatal("Down after a range should advance from its endpoint without reading skipped articles")
	}
	key(qt.Key_Home, qt.NoModifier)
	key(qt.Key_Down, qt.ShiftModifier)
	key(qt.Key_Down, qt.ShiftModifier)
	key(qt.Key_S, qt.NoModifier)
	if s.list.CurrentRow() != 2 || s.current.id != "offline" || s.items[2].read {
		t.Fatal("starring the group moved the keyboard focus or opened an article")
	}
	s.loadDemoArticle()
	if s.list.CurrentRow() != 3 || len(s.bulk.selected) != 3 {
		t.Fatal("a new arrival moved the focus to a different article")
	}
	key(qt.Key_Return, qt.NoModifier)
	if s.current.id != "paging" || s.current.read || !s.items[1].read {
		t.Fatal("Enter should open the focused article after refresh")
	}
}

func checkBatchSync(t *testing.T) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	const endpoint = "https://example.invalid/api/greader.php"
	const prefix = "tag:google.com,2005:reader/item/000000000000000"
	lib, err := db.Import(t.Context(), endpoint, "reader", nil, []store.Article{
		{ID: prefix + "1", Published: 3}, {ID: prefix + "2", Published: 2}, {ID: prefix + "3", Published: 1, Read: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	s.showLibrary(lib)
	b := &s.bulk
	s.selectRow(0)
	if s.current.read || len(s.session.pending) != 0 {
		t.Fatal("opening queued a read before navigation")
	}
	s.selectRow(2)
	if !s.items[0].read || len(b.stack) != 0 || len(s.session.pending) != 1 || !s.pendingButton.IsVisible() {
		t.Fatal("read on leaving should be separately reversible")
	}
	s.cancelPending([]int64{s.session.pending[0].Revision})
	waitForGUI(t, func() bool { return !b.saving })
	s.selectRow(0)
	if s.current.read || len(s.session.pending) != 0 || s.pendingButton.IsVisible() {
		t.Fatal("failed to restore auto-read")
	}
	// A stale target must abort the whole operation, including the undo step.
	s.load(append(slices.Clone(s.items), article{id: "not-cached", name: "Missing"}))
	if !b.includeNew.IsVisible() {
		t.Fatal("missing explicit opt-in for new rows")
	}
	b.includeNew.Trigger()
	waitForGUI(t, func() bool { return !b.saving })
	if len(b.stack) != 0 || s.items[0].read || s.items[1].read || len(s.session.pending) != 0 || !strings.Contains(s.StatusBar().CurrentMessage(), "Could not save") {
		t.Fatal("failed batch changed local state or hid the error")
	}
	s.load(articles(nil, lib.Articles))
	b.markAll.Trigger()
	if !b.saving || b.markAll.IsEnabled() || s.star.IsEnabled() || s.Close() {
		t.Fatal("local commit must finish before close or another edit")
	}
	s.account.Click()
	if s.session == nil {
		t.Fatal("disconnect lost pending batch")
	}
	s.applyTimeline(store.Timeline{OldestFirst: true, Excerpts: 2})
	waitForGUI(t, func() bool { return !b.saving })
	if len(s.session.pending) != 2 || !s.items[2].read || !s.items[1].read || !s.items[0].read {
		t.Fatal("offline changes applied to wrong rows after reordering")
	}
	b.undo.Click()
	waitForGUI(t, func() bool { return !b.saving })
	saved, err := db.Restore(t.Context())
	if err != nil || len(saved.Pending) != 0 || !slices.Equal(saved.Pending, s.session.pending) || saved.Articles[0].Read || saved.Articles[1].Read || !saved.Articles[2].Read {
		t.Fatal("offline undo did not cancel unsent changes")
	}
	// Hold a server response while undoing a batch from the connected reader.
	posted := make(chan string, 8)
	release := make(chan struct{})
	transport := testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "ClientLogin"):
			writeResponse(t, w, "Auth=fixture")
		case strings.HasSuffix(r.URL.Path, "/token"):
			writeResponse(t, w, "fixture")
		case strings.HasSuffix(r.URL.Path, "/edit-tag"):
			if r.FormValue("a") == freshrss.Starred || r.FormValue("r") == freshrss.Starred {
				posted <- r.FormValue("a")
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
			}
			writeResponse(t, w, "OK")
		default:
			w.WriteHeader(404)
		}
	})
	client, err := freshrss.Login(t.Context(), transport, endpoint, "reader", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	s.connected(&session{client: client, initial: saved})
	c := s.session
	waitForGUI(t, func() bool { return len(c.pending) == 0 })
	c.syncing = &refresh{}
	b.selectAll.Trigger()
	b.star.Trigger()
	waitForGUI(t, func() bool { return !b.saving })
	if len(c.pending) != 3 || !s.uploadTimer.IsActive() || len(posted) != 0 {
		t.Fatal("batch should wait one minute before uploading")
	}
	expireUploads(s)
	waitForGUI(t, func() bool { return len(posted) == 1 })
	b.undo.Click()
	waitForGUI(t, func() bool { return !b.saving })
	if len(c.pending) != 1 || c.pending[0].Value || len(c.syncing.edits) != 6 {
		t.Fatal("only the in-flight change needs a corrective upload")
	}
	close(release)
	waitForGUI(t, func() bool { return !c.busy })
	if len(c.pending) != 1 || !s.uploadTimer.IsActive() || len(posted) != 1 {
		t.Fatal("late acknowledgement lost the reversal or sent it early")
	}
	expireUploads(s)
	waitForGUI(t, func() bool { return len(c.pending) == 0 })
	if len(posted) != 2 || <-posted != freshrss.Starred || <-posted != "" {
		t.Fatal("expected only the original star and its reversal")
	}
	for i := range lib.Articles {
		lib.Articles[i].Starred = true
	}
	s.finishSync(lib, nil)
	saved, err = db.Restore(t.Context())
	if err != nil || len(saved.Pending) != 0 {
		t.Fatal("undo was not acknowledged")
	}
	for i, a := range s.items {
		if a.starred || saved.Articles[i].Starred {
			t.Fatal("stale sync overwrote undo")
		}
	}
	s.read.Click()
	waitForGUI(t, func() bool { return !b.saving })
	s.account.Click()
	if s.uploadTimer.IsActive() || len(b.stack) > 0 || b.undo.IsVisible() || len(b.selected) > 0 {
		t.Fatal("disconnect leaked account actions")
	}
	s.Close()
}

func checkProtectedRanges(t *testing.T) {
	items := []article{{id: "a", published: time.Now()}, {id: "b", published: time.Now().AddDate(0, 0, -8)}, {id: "c", published: time.Now().AddDate(0, 0, -32)}}
	s := newShell(items, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	s.list.SetCurrentRow(1)
	s.load(append([]article{{id: "new", published: time.Now().AddDate(0, 0, -40)}}, items...))
	for kind, want := range map[readRange][]string{above: {"a"}, below: {"c"}, weekOld: {"b", "c"}, monthOld: {"c"}} {
		if got := s.readTargets(kind); !slices.Equal(got, want) {
			t.Fatalf("range %d: %v", kind, got)
		}
	}
	s.bulk.markAll.Trigger()
	if s.items[0].read || s.bulk.unread != 1 || !s.bulk.includeNew.IsVisible() {
		t.Fatal("new arrival was not protected")
	}
	s.undoChange()
	s.bulk.includeNew.Trigger()
	if s.bulk.unread != 0 || len(s.bulk.stack) != 1 {
		t.Fatal("explicit inclusion failed")
	}
	s.Close()
}
