package main

import (
	"slices"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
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
	checkSubscriptionUnreadFilter(t)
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
	accent := qt.NewQColor3(44, 115, 116)
	defer accent.Delete()
	palette.SetColor2(qt.QPalette__Highlight, accent)
	s.SetPalette(palette)
	events()
	if feed.Icon(0).CacheKey() == before || feed.Icon(0).CacheKey() != s.feedIcons["Field Notes"].CacheKey() {
		t.Fatal("sidebar and timeline did not refresh local initials together")
	}
	selectionPixel := func() *qt.QColor {
		row := tree.VisualItemRect(tree.CurrentItem())
		pix := tree.Viewport().Grab()
		scale := pix.DevicePixelRatio()
		// Sample the fill between the label and count.
		x := tree.Viewport().Width() * 3 / 4
		return pix.ToImage().PixelColor(int(float64(x)*scale), int(float64(row.Center().Y())*scale))
	}
	inactive := selectionPixel()
	want := selectionSurface(palette, qt.QPalette__Inactive, qt.QPalette__Window)
	defer want.Delete()
	if inactive.Name() != want.Name() {
		t.Fatalf("inactive sidebar selection is %s, want %s after palette change", inactive.Name(), want.Name())
	}
	tree.SetFocus()
	events()
	active := selectionPixel()
	ink := palette.Color(qt.QPalette__Active, qt.QPalette__WindowText)
	fg, bg := luminance(ink.Red(), ink.Green(), ink.Blue()), luminance(active.Red(), active.Green(), active.Blue())
	if !tree.HasFocus() || active.Rgba() == inactive.Rgba() || max(fg, bg)+0.05 < 4.5*(min(fg, bg)+0.05) {
		t.Fatal("keyboard focus should produce a distinct, readable sidebar selection")
	}
	s.Close()
}

func checkSubscriptionUnreadFilter(t *testing.T) {
	s := newShell(demoLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	const folder, feed = "folder:Outdoors", "feed:Field Notes"
	selectSidebar := func(key string) {
		t.Helper()
		for _, f := range s.filters {
			if f.key == key {
				s.tree.SetCurrentItem(f.node)
				return
			}
		}
		t.Fatalf("missing sidebar item %q", key)
	}
	check := func(unread bool, ids ...string) {
		t.Helper()
		var visible []string
		for i, a := range s.items {
			if !s.list.Item(i).IsHidden() {
				visible = append(visible, a.id)
			}
		}
		if !s.unreadOnly.IsVisible() || s.unreadOnly.IsChecked() != unread || !slices.Equal(visible, ids) {
			t.Fatalf("%s: unread only %t, visible %v; want unread only %t and %v",
				s.filters[s.active].key, s.unreadOnly.IsChecked(), visible, unread, ids)
		}
	}

	selectSidebar(folder)
	check(false, "lake", "ferry", "pier")
	s.unreadOnly.Click()
	check(true, "lake", "ferry")
	selectSidebar(feed)
	check(true, "lake")
	s.unreadOnly.Click()
	check(false, "lake", "pier")

	selectSidebar("unread")
	selectSidebar(folder)
	check(true, "lake", "ferry")
	selectSidebar("unread")
	s.goToScope(feed)
	check(true, "lake")

	selectSidebar("unread")
	s.applySearch(store.SavedSearch{Scope: folder})
	check(false, "lake", "ferry", "pier")
}
