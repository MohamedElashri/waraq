package main

import (
	"slices"
	"testing"

	qt "github.com/mappu/miqt/qt6"
)

func checkSmartFeeds(t *testing.T) {
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	s.tree.SetCurrentItem(s.filters[2].node) // Unread
	preview := s.current
	if preview == nil || preview.read {
		t.Fatal("expected an unread preview")
	}
	open := func() (*qt.QDialog, *qt.QListWidget) {
		t.Helper()
		d := s.configureSmartFeeds()
		events()
		focus := d.FocusWidget()
		if focus == nil || !focus.Inherits("QListWidget") || focus.AccessibleName() != "Smart feeds" {
			t.Fatal("missing smart feed list focus")
		}
		return d, qt.UnsafeNewQListWidget(focus.UnsafePointer())
	}
	d, list := open()
	if list.Count() != 6 || list.Item(0).Flags()&qt.ItemIsUserCheckable != 0 || list.Item(0).CheckState() != qt.Checked {
		t.Fatal("All articles must stay visible")
	}
	list.Item(2).SetCheckState(qt.Unchecked)
	d.Reject()
	events()
	if s.filters[2].node.IsHidden() || s.active != 2 || len(s.workspace.HiddenSmartFeeds) != 0 {
		t.Fatal("cancel applied smart feed edits")
	}
	d, list = open()
	list.Item(2).SetCheckState(qt.Unchecked)
	for _, child := range d.Children() {
		if child.Inherits("QPushButton") {
			button := qt.UnsafeNewQPushButton(child.UnsafePointer())
			if button.Text() == "Move &Down" {
				button.Click()
				break
			}
		}
	}
	d.Accept()
	events()
	if !slices.Equal(s.workspace.SmartFeedOrder, []string{"today", "all", "unread", "starred", "continue", "later"}) ||
		!s.filters[2].node.IsHidden() || s.tree.TopLevelItem(1).Text(0) != "Today" {
		t.Fatal("smart feed visibility or order was lost")
	}
	if s.active != 0 || s.tree.CurrentItem().Text(0) != "All articles" || s.current != preview || preview.read {
		t.Fatal("hiding the active feed must fall back to All articles without changing the open article")
	}
	view := s.currentView()
	view.Scope = "unread"
	view.Workspace.SmartFeedOrder = []string{"today", "today", "obsolete"}
	view.Workspace.HiddenSmartFeeds = []string{"all", "unread", "folder:Technology"}
	s.restoreWorkspace(view)
	s.resetLibrary(nil, sampleLibrary(), view)
	if s.active != 0 || s.filters[0].node.IsHidden() || !s.filters[2].node.IsHidden() ||
		s.tree.TopLevelItem(1).Text(0) != "Today" || s.tree.TopLevelItem(2).Text(0) != "All articles" ||
		s.smartFeedHidden("folder:Technology") {
		t.Fatal("invalid smart feed settings lost navigation after restore")
	}
	s.tree.SetCurrentItem(s.tree.TopLevelItem(1))
	if s.filters[s.active].key != "today" {
		t.Fatal("moving a smart feed changed its scope")
	}
	d, _ = open()
	for _, child := range d.Children() {
		if child.Inherits("QDialogButtonBox") {
			box := qt.UnsafeNewQDialogButtonBox(child.UnsafePointer())
			box.Button(qt.QDialogButtonBox__RestoreDefaults).Click()
			break
		}
	}
	d.Accept()
	events()
	if s.active != 1 || s.tree.CurrentItem().Text(0) != "Today" || s.filters[2].node.IsHidden() ||
		s.tree.TopLevelItem(1).Text(0) != "All articles" {
		t.Fatal("restore defaults lost the active feed or kept custom order and visibility")
	}
	s.Close()
}
