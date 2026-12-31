package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkOffline(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	db, empty, err := openLibrary()
	if err != nil || empty.ID != 0 {
		t.Fatalf("new library: %v", err)
	}
	defer closeTestLibrary(t, db)
	midnight := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("local", 3600))
	subs := []freshrss.Subscription{{ID: "f", Title: "Journal", Folder: "Science"}}
	rows := []store.Article{
		{ID: "new", Title: "Quasar", Text: "Light", Published: midnight.Unix(), FeedID: "f"},
		{ID: "old", Title: "Atlas", Text: "Strange orbit", Published: midnight.Unix() - 1, FeedID: "f"},
	}
	for i := range 24 {
		rows = append(rows, store.Article{ID: fmt.Sprint(i), Title: "Notes", FeedID: "f", Published: midnight.Unix() - int64(i+2),
			HTML: strings.Repeat("<p>Survey</p>", 80), Text: strings.Repeat("Survey ", 80)})
	}
	lib, err := db.Import(t.Context(), "https://example.invalid/api/greader.php", "reader", subs, rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	start := func(db *store.DB, lib store.Library) *shell {
		s := newShell(nil, func(*qt.QUrl) bool { return false })
		s.db = db
		s.showLibrary(lib)
		qt.QCoreApplication_ProcessEvents()
		if s.session == nil || s.session.client != nil || s.refresh.Text() != "Reconnect" {
			t.Fatal("expected disconnected cached account")
		}
		return s
	}
	s := start(db, lib)
	defer s.Delete()
	s.checkDay(midnight.Add(-time.Second))
	s.tree.SetCurrentItem(s.filters[1].node)
	if s.current.id != "old" || !s.list.Item(0).IsHidden() {
		t.Fatal("wrong preview before local midnight")
	}
	s.checkDay(midnight)
	if s.current.id != "new" || !s.list.Item(1).IsHidden() || s.filters[1].node.Text(1) != "1" {
		t.Fatal("Today did not roll over at local midnight")
	}
	s.tree.SetCurrentItem(s.filters[len(s.filters)-1].node)
	s.search.SetText(" ORBIT ")
	if s.current.id != "old" || s.current.read {
		t.Fatal("cached body search changed read state or missed result")
	}
	s.search.SetText("quAsar")
	if s.current.id != "new" || s.current.read {
		t.Fatal("cached title search failed")
	}
	s.search.SetText("survey")
	s.selectRow(11)
	s.star.Click()
	a := defaultAppearance()
	a.Theme, a.ColumnWidth, a.LineSpacing, a.ParagraphSpacing = "Sepia", "Wide", "Relaxed", "Compact"
	s.applyAppearance(a)
	s.larger.Click()
	s.splitter.SetSizes([]int{190, 260, 650})
	qt.QCoreApplication_ProcessEvents()
	s.view.VerticalScrollBar().SetValue(210)
	s.list.VerticalScrollBar().SetValue(170)
	v := s.currentView()
	widths := s.splitter.Sizes()
	if v.ListScroll != 170 || v.Scroll != 210 || !s.Close() {
		t.Fatal("could not save scrolled view")
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, lib, err = openLibrary()
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	restored := start(db, lib)
	defer restored.Delete()
	got := restored.currentView()
	if got.Scope != "feed:f" || got.Search != "survey" || got.Article != "9" || got.FontSize != 14 || got.ListScroll != 170 || got.Scroll != 210 || !slices.Equal(restored.splitter.Sizes(), widths) {
		t.Fatalf("restore got scope=%q query=%q id=%q size=%d list=%d scroll=%d widths=%v (want %v)", got.Scope, got.Search, got.Article, got.FontSize, got.ListScroll, got.Scroll, restored.splitter.Sizes(), widths)
	}
	if got.Appearance != v.Appearance {
		t.Fatalf("appearance changed after restart: got %+v, want %+v", got.Appearance, v.Appearance)
	}
	if restored.current.read || !restored.current.starred || len(restored.session.pending) != 1 || restored.session.pending[0].Flag != freshrss.Starred {
		t.Fatal("closing should keep the open article unread and preserve the pending star")
	}
	emptySearch := lib.View
	emptySearch.Search, emptySearch.Article = "surveyx", ""
	restored.resetLibrary(lib.Subscriptions, articles(lib.Subscriptions, lib.Articles), emptySearch)
	qt.QCoreApplication_ProcessEvents()
	if restored.current != nil || !restored.search.HasFocus() || restored.search.HasSelectedText() {
		t.Fatal("an empty saved search should reopen ready to edit")
	}
	restored.search.Backspace()
	if restored.search.Text() != "survey" || restored.current == nil {
		t.Fatal("correcting a saved query did not recover its matches")
	}
	restored.account.Click()
	hidden, err := db.Restore(t.Context())
	if err != nil || hidden.ID != 0 || restored.search.Text() != "" || restored.current != nil || len(restored.items) != 0 || !restored.signIn.demo.IsVisible() {
		t.Fatal("disconnect exposed the cached library")
	}
	if restored.appearance != got.Appearance || hidden.View.Appearance != got.Appearance {
		t.Fatal("disconnect changed the shared reader appearance")
	}
	restored.signIn.demo.Click()
	if restored.current == nil || restored.current.id != "offline" || restored.session != nil || restored.search.Text() != "" {
		t.Fatal("demo did not open independently of the disconnected account")
	}
	restored.refresh.Click()
	if len(restored.items) != 9 || restored.refresh.IsEnabled() {
		t.Fatal("expected one additional article in the demo")
	}
	restored.Close()
	hidden, err = db.Restore(t.Context())
	if err != nil || hidden.ID != 0 || len(hidden.Articles) != 0 || len(hidden.Pending) != 0 {
		t.Fatal("demo persisted articles or activated a hidden account")
	}
}
