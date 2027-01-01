package main

import (
	"fmt"
	"slices"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
)

func checkCompactWorkspace(t *testing.T) {
	t.Helper()
	items := make([]article, 30)
	for i := range items {
		items[i] = article{id: fmt.Sprint(i), name: fmt.Sprintf("Article %d", i), html: "<p>Text</p>"}
	}
	s := newShell(items, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	s.splitter.SetSizes([]int{240, 350, 610})
	widths := s.splitter.Sizes()
	s.Resize(530, 520)
	events()
	if s.compactPage != compactTimeline || !s.list.IsVisible() || s.readerWidget.IsVisible() || s.tree.IsVisible() || !s.search.IsVisible() {
		t.Fatal("narrow workspace should start on the article list")
	}
	s.tools.compactNav.Click()
	events()
	if !s.tree.IsVisible() || !s.tree.HasFocus() || s.listPane.IsVisible() || s.readerWidget.IsVisible() {
		t.Fatal("Feeds should open the full-width library")
	}
	key := func(target *qt.QWidget, key qt.Key) {
		event := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(key), qt.NoModifier)
		defer event.Delete()
		qt.QCoreApplication_SendEvent(target.QObject, event.QEvent)
		events()
	}
	key(s.tree.QWidget, qt.Key_Return)
	s.list.SetCurrentRow(15)
	s.list.ScrollToItem2(s.list.Item(15), qt.QAbstractItemView__PositionAtCenter)
	events()
	priorScroll := s.list.VerticalScrollBar().Value()
	key(s.list.QWidget, qt.Key_Return)
	if !s.view.IsVisible() || !s.view.HasFocus() || s.listPane.IsVisible() || s.search.IsVisible() || s.tools.compactNav.Text() != "Back to Articles" || s.current.id != "15" {
		t.Fatal("Enter should open the selected story in the full-width reader")
	}
	s.tools.compactNav.Click()
	events()
	if !s.list.HasFocus() || s.current.id != "15" || s.list.CurrentRow() != 15 || s.list.VerticalScrollBar().Value() != priorScroll {
		t.Fatal("Back to Articles should restore selection, focus and timeline position")
	}
	key(s.list.QWidget, qt.Key_Return)
	s.Resize(1200, 780)
	events()
	if s.compactPage != compactOff || !s.list.IsVisible() || !s.view.IsVisible() || !s.tree.IsVisible() || !s.view.HasFocus() || !slices.Equal(s.splitter.Sizes(), widths) {
		t.Fatalf("widening should restore the saved panes and reader focus, sizes %v want %v", s.splitter.Sizes(), widths)
	}
	s.Close()
}

func checkTimelineEmptyActions(t *testing.T) {
	t.Helper()
	s := newShell([]article{{id: "read", name: "Read article", read: true}}, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	s.goToScope("unread")
	if !s.emptyAction.IsVisible() || s.emptyAction.Text() != "Show All Articles" {
		t.Fatal("caught-up view lacks an action to return to All Articles")
	}
	s.emptyAction.Click()
	if !s.list.IsVisible() || s.filters[s.active].key != "all" || s.unreadOnly.IsChecked() {
		t.Fatal("empty view action did not restore all articles")
	}
	s.session = &session{client: &freshrss.Client{}, cancel: func() {}}
	s.subscribe.DefaultAction().SetEnabled(true)
	s.load(nil)
	if !s.emptyAction.IsVisible() || s.emptyAction.Text() != "Add Feed..." {
		t.Fatal("empty connected account lacks an Add Feed action")
	}
	s.emptyAction.Click()
	events()
	dialog := qt.QApplication_ActiveModalWidget()
	if dialog == nil || dialog.WindowTitle() != "Subscribe to Feed" {
		t.Fatal("empty account should open the same dialog as the subscription menu")
	}
	dialog.Close()
	s.session = nil
	s.Close()
}
