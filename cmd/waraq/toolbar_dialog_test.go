package main

import (
	"slices"
	"testing"

	qt "github.com/mappu/miqt/qt6"
)

func checkToolbarDialog(t *testing.T) {
	t.Helper()
	parent := qt.NewQWidget2()
	defer parent.Delete()
	parent.Resize(850, 590)
	parent.Show()
	events := qt.QCoreApplication_ProcessEvents
	defaults := []toolbarChoice{{"read", "Mark Read", false}, {"star", "Star", false}}
	current := []toolbarChoice{{"star", "Star", true}, {"read", "Mark Read", false}}
	var got []toolbarChoice
	var gotOptions toolbarOptions
	open := func() *qt.QDialog {
		t.Helper()
		options := toolbarOptions{compact: true, widthPercent: 75, hiddenControls: []string{"images", "subscribe"}}
		d := configureToolbar(parent, current, defaults, options, func(choices []toolbarChoice, options toolbarOptions) {
			got, gotOptions = choices, options
		})
		events()
		if d.FocusWidget() == nil || d.FocusWidget().AccessibleName() != "Toolbar commands" {
			t.Fatal("dialog did not focus the command list")
		}
		return d
	}
	key := func(k qt.Key) {
		t.Helper()
		for _, kind := range []qt.QEvent__Type{qt.QEvent__KeyPress, qt.QEvent__KeyRelease} {
			e := qt.NewQKeyEvent(kind, int(k), qt.NoModifier)
			qt.QCoreApplication_SendEvent(qt.QApplication_FocusWidget().QObject, e.QEvent)
			e.Delete()
		}
		events()
	}
	d := open()
	key(qt.Key_Space)
	d.Reject()
	events()
	if got != nil || !current[0].hidden {
		t.Fatal("cancel applied a draft toolbar change")
	}

	d = open()
	key(qt.Key_Tab) // Move Up is disabled on the first row.
	key(qt.Key_Space)
	key(qt.Key_Up)
	key(qt.Key_Space)
	key(qt.Key_Tab)
	key(qt.Key_Tab)
	if d.FocusWidget().AccessibleName() != "Button style" {
		t.Fatal("expected style after the enabled move button")
	}
	key(qt.Key_Home)
	key(qt.Key_Tab)
	if d.FocusWidget().AccessibleName() != "Toolbar width" {
		t.Fatal("expected toolbar width after button style")
	}
	key(qt.Key_Down)
	key(qt.Key_Tab)
	key(qt.Key_Space)
	d.Accept()
	events()
	if gotOptions.compact || gotOptions.widthPercent != 70 || !slices.Equal(gotOptions.hiddenControls, []string{"library", "images", "subscribe"}) ||
		!slices.Equal(got, []toolbarChoice{{"read", "Mark Read", true}, {"star", "Star", true}}) || current[0].id != "star" {
		t.Fatalf("unexpected toolbar draft %+v, options %+v", got, gotOptions)
	}

	d = open()
	for _, child := range d.Children() {
		if child.Inherits("QDialogButtonBox") {
			buttons := qt.UnsafeNewQDialogButtonBox(child.UnsafePointer())
			buttons.Button(qt.QDialogButtonBox__RestoreDefaults).Click()
			break
		}
	}
	d.Accept()
	events()
	if gotOptions.compact || gotOptions.widthPercent != 100 || len(gotOptions.hiddenControls) != 0 || !slices.Equal(got, defaults) {
		t.Fatal("restore defaults did not reset the toolbar")
	}
}
