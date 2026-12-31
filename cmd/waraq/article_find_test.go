package main

import (
	"fmt"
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

func checkMixedArticle(t *testing.T) {
	t.Helper()
	const body = `<article dir="RTL"><p>QML 2: تَجْرِبَةٌ جَدِيدَةٌ.</p>
<p dir="auto">English text. هُنَا</p>
<p dir="auto"><bdi>Linux 6.8</bdi> أَخْبَارٌ عَنِ الإِصْدَارِ</p></article>
<p>اُكْتُبْ <code>go test ./...</code> ثُمَّ <span dir="ltr">Qt (beta)</span>.</p>`
	s := newShell([]article{{id: "rtl", name: "2026: وَرَقٌ", html: body}}, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	qt.QCoreApplication_ProcessEvents()
	for phrase, dir := range map[string]qt.LayoutDirection{
		"QML 2": qt.RightToLeft, "English text": qt.LeftToRight,
		"Linux 6.8": qt.RightToLeft, "اُكْتُبْ": qt.RightToLeft,
	} {
		cursor := s.view.Document().Find(phrase)
		defer releaseCursor(cursor)
		if cursor.IsNull() || cursor.Block().TextDirection() != dir {
			t.Errorf("unexpected direction or missing text for %q", phrase)
		}
	}
	s.openArticleFind()
	for _, phrase := range []string{"go test ./...", "اُكْتُبْ go test ./... ثُمَّ", "ثُمَّ Qt (beta).", "أَخْبَارٌ"} {
		s.find.entry.SetText(phrase)
		cursor := s.view.TextCursor()
		defer releaseCursor(cursor)
		if got := withoutIsolates(cursor.SelectedText()); got != phrase {
			t.Fatalf("found %q, want %q", got, phrase)
		}
		s.view.Copy()
		if got := qt.QGuiApplication_Clipboard().Text(); got != phrase {
			t.Fatalf("copied %q, want %q", got, phrase)
		}
	}
	s.Close()
}

func checkIndexedSearch(t *testing.T) {
	const word = "خَبَرٌ"
	items := make([]article, 1100)
	for i := range items {
		items[i] = article{id: fmt.Sprint(i), name: "Test", text: strings.Repeat("English", 40)}
	}
	items[12].text = word
	items[12].html = "<p>\U00010400 " + word + " end</p>"
	items[19].name = "العَرَبِيُّ"
	items[23].readerText = "مَقَالٌ"
	s := newShell(items, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	verify := func(q, id string) {
		t.Helper()
		s.search.SetText(q)
		waitForGUI(t, func() bool { return s.index.cancel == nil })
		if s.bulk.matches != 1 || s.current == nil || s.current.id != id {
			t.Fatal("wrong search result", q)
		}
	}
	s.bulk.selectAll.Trigger()
	s.search.SetText("English")
	if s.read.IsEnabled() || s.bulk.read.IsEnabled() || s.bulk.markAll.IsEnabled() {
		t.Fatal("search left read actions targeting the previous selection")
	}
	s.search.SetText("missing")
	verify("العربي", "19")
	if !s.read.IsEnabled() || !s.bulk.read.IsEnabled() {
		t.Fatal("read actions unavailable after search completed")
	}
	verify("مقال", "23")
	verify("خبر", "12")
	s.openArticleFind()
	s.find.entry.SetText("خبر")
	cursor := s.view.TextCursor()
	defer releaseCursor(cursor)
	if cursor.SelectedText() != word {
		t.Fatal("selection lost tashkeel or UTF-16 offsets")
	}
	s.view.Copy()
	if qt.QGuiApplication_Clipboard().Text() != word {
		t.Fatal("copied text changed")
	}
	s.search.SetText("English")
	s.search.Clear()
	qt.QCoreApplication_ProcessEvents()
	if s.bulk.matches != 1100 || s.index.cancel != nil {
		t.Fatal("stale results after clear")
	}
	s.Close()
}
