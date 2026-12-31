package main

import (
	"testing"

	qt "github.com/mappu/miqt/qt6"
)

func TestFeedInitials(t *testing.T) {
	for name, want := range map[string]string{
		"The Go Blog": "GB", "Qt Blog": "QB", "the": "T", "123 Times": "1T",
		"field-notes": "FN", "  ... ": "?", "\u00e9tude": "\u00c9", "\u65b0\u805e": "\u65b0",
	} {
		if got := feedInitials(name); got != want {
			t.Errorf("initials for %q = %q, want %q", name, got, want)
		}
	}
}

func checkSidebar(t *testing.T) {
	checkSmartFeeds(t)
	s := newShell([]article{{id: "a", feed: "Field Notes", folder: "Outdoors"}}, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	tree := s.tree
	if !tree.AllColumnsShowFocus() || tree.HeaderItem().Text(1) != "Unread" {
		t.Fatal("missing row focus or unread column label")
	}
	tree.SetFocus()
	tree.SetCurrentItem(s.filters[3].node) // Starred
	next := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(qt.Key_Down), qt.NoModifier)
	defer next.Delete()
	for _, key := range []string{"continue", "later"} {
		qt.QCoreApplication_SendEvent(tree.QObject, next.QEvent)
		events()
		if s.filters[s.active].key != key {
			t.Fatalf("missed %s", key)
		}
	}
	qt.QCoreApplication_SendEvent(tree.QObject, next.QEvent)
	events()
	if tree.CurrentItem().Text(0) != "Outdoors" || s.filters[s.active].key != "folder:Outdoors" {
		t.Fatal("arrow navigation stopped on the Subscriptions heading")
	}
	s.showLibraryAction.Trigger()
	events()
	if !s.list.HasFocus() || s.current.read {
		t.Fatal("hiding the focused library should focus the timeline without opening the preview")
	}
	s.search.SetFocus()
	s.showLibraryAction.Trigger()
	s.showLibraryAction.Trigger()
	events()
	if !s.search.HasFocus() {
		t.Fatal("toggling the library interrupted an active search")
	}
	s.showLibraryAction.Trigger()

	feed := tree.CurrentItem().Child(0)
	label := func() string { return feed.Data(0, int(qt.AccessibleTextRole)).ToString() }
	if feed.TextAlignment(1)&int(qt.AlignRight) == 0 || feed.Text(1) != "1" || label() != "Field Notes, 1 unread" {
		t.Fatal("incorrect unread count or accessible feed name")
	}
	s.selectRow(0)
	if feed.Text(1) != "1" || label() != "Field Notes, 1 unread" {
		t.Fatal("opening a story prematurely changed the sidebar")
	}
	s.goToScope("all")
	if feed.Text(1) != "" || label() != "Field Notes, 0 unread" {
		t.Fatal("stale unread count after leaving a story")
	}

	s.list.SetFocus()
	before := feed.Icon(0).CacheKey()
	palette := qt.NewQPalette7(s.Palette())
	defer palette.Delete()
	palette.SetColor2(qt.QPalette__Midlight, s.Palette().ColorWithCr(qt.QPalette__Mid))
	s.SetPalette(palette)
	events()
	if feed.Icon(0).CacheKey() == before || feed.Icon(0).CacheKey() != s.feedIcons["Field Notes"].CacheKey() {
		t.Fatal("sidebar and timeline did not refresh local initials together")
	}
	if tree.Palette().ColorWithCr(qt.QPalette__Highlight).Name() != palette.ColorWithCr(qt.QPalette__Midlight).Name() {
		t.Fatal("inactive sidebar kept the old selection color after a palette change")
	}
	tree.SetFocus()
	events()
	if tree.Palette().ColorWithCr(qt.QPalette__Highlight).Name() != palette.ColorWithCr(qt.QPalette__Highlight).Name() {
		t.Fatal("keyboard focus did not restore the system selection color")
	}
	s.Close()
}
