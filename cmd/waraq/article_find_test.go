package main

import (
	"runtime"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"
)

func checkArticleFind(t *testing.T) {
	t.Helper()
	body := "<p>\U00010400 First <b>Mi</b>x.+</p><p>mixed</p>" + strings.Repeat("<p>Some text.</p>", 60) +
		"<table><tr><td>\u0648\u0631\u0642</td><td>MIX.+</td></tr></table><p>End</p>"
	s := newShell([]article{{id: "first", name: "Title", html: body}}, func(*qt.QUrl) bool { t.Fatal("unexpected external link"); return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	s.search.SetText("title")
	press := func(key qt.Key, mod qt.KeyboardModifier) {
		t.Helper()
		target := qt.QApplication_FocusWidget()
		if target == nil {
			t.Fatal("missing shortcut target")
		}
		event := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(key), mod)
		defer event.Delete()
		qt.QCoreApplication_SendEvent(target.QObject, event.QEvent)
		events()
	}
	press(qt.Key_F, qt.ControlModifier|qt.ShiftModifier)
	f := &s.find
	if !f.entry.HasFocus() || !f.bar.IsVisible() || f.next.IsEnabled() || f.previous.IsEnabled() {
		t.Fatal("empty find bar did not open with focus and disabled controls")
	}
	match := func(text, label string) {
		t.Helper()
		cursor := s.view.TextCursor()
		defer releaseCursor(cursor)
		if got := cursor.SelectedText(); got != text || f.count.Text() != label {
			t.Fatalf("find selected %q (%q), want %q (%q)", got, f.count.Text(), text, label)
		}
	}
	f.entry.SetText("mix.+")
	match("Mix.+", "1 of 2")
	press(qt.Key_Return, qt.ShiftModifier)
	match("MIX.+", "2 of 2")
	bar := s.view.VerticalScrollBar()
	if bar.Value() == 0 {
		t.Fatal("matching text outside viewport was not revealed")
	}
	press(qt.Key_Return, qt.NoModifier)
	match("Mix.+", "1 of 2")
	press(qt.Key_F3, qt.NoModifier)
	match("MIX.+", "2 of 2")
	press(qt.Key_F3, qt.ShiftModifier)
	match("Mix.+", "1 of 2")
	f.next.Click()
	match("MIX.+", "2 of 2")
	bar.SetValue(80)
	s.redrawImages()
	events()
	match("MIX.+", "2 of 2")
	if !f.entry.HasFocus() || bar.Value() != 80 {
		t.Fatal("find redraw lost focus or position")
	}
	// Exercise cursor cleanup while the document is repeatedly replaced.
	for range 4 {
		for range 64 {
			s.findNext(false)
		}
		runtime.GC()
		s.redrawImages()
		events()
		match("MIX.+", "2 of 2")
	}
	f.entry.SetText("absent")
	match("", "No matches")
	if f.next.IsEnabled() || f.previous.IsEnabled() {
		t.Fatal("enabled navigation without matches")
	}
	f.entry.SetText("end")
	match("End", "1 of 1")
	press(qt.Key_Escape, qt.NoModifier)
	cursor := s.view.TextCursor()
	defer releaseCursor(cursor)
	if !s.view.HasFocus() || f.bar.IsVisible() || f.entry.Text() != "" || cursor.HasSelection() || s.search.Text() != "title" || s.current.read {
		t.Fatal("closing find failed to restore the reader or changed library state")
	}
	press(qt.Key_F3, qt.NoModifier)
	if !f.entry.HasFocus() || !f.bar.IsVisible() {
		t.Fatal("F3 did not open hidden find bar")
	}
	s.Close()
}
