package main

import (
	"slices"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func checkAppearance(t *testing.T) {
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	s.search.SetText("waterline")
	s.focusAction.SetChecked(true)
	qt.QCoreApplication_ProcessEvents()
	if s.current.id != "lake" || !strings.Contains(s.view.ToPlainText(), "By Mira Bell") {
		t.Fatal("expected a preview with a byline")
	}
	bar := s.view.VerticalScrollBar()
	bar.SetValue(bar.Maximum() / 2)
	items := slices.Clone(s.items)
	items[s.list.CurrentRow()].author = "New Author"
	s.load(items)
	if !strings.Contains(s.view.ToPlainText(), "By New Author") || s.current.read || bar.Value() == 0 {
		t.Fatal("byline refresh lost the preview or reading position")
	}
	palette := s.list.Palette()
	background := palette.ColorWithCr(qt.QPalette__Base).Name()
	initialCursor := s.view.Document().Find("waterline")
	initial := initialCursor.BlockFormat()
	releaseCursor(initialCursor)
	before := s.view.Viewport().Width()
	a := defaultAppearance()
	a.Theme, a.ColumnWidth, a.LineSpacing, a.ParagraphSpacing = "Dark", "Narrow", "Relaxed", "Compact"
	a.FontSize = 14
	// Offscreen Qt can return a generic alias for the system fixed font.
	// Exercise a real family available in the Reader Appearance picker.
	for _, family := range qt.QFontDatabase_Families() {
		if qt.QFontDatabase_IsFixedPitch(family) && family != s.view.Document().DefaultFont().Family() {
			a.FontFamily = family
			break
		}
	}
	if a.FontFamily == "" {
		t.Fatal("install a fixed-width font to test article typography")
	}
	s.applyAppearance(a)
	qt.QCoreApplication_ProcessEvents()
	doc := s.view.Document()
	body := doc.Find("waterline")
	defer releaseCursor(body)
	format := body.BlockFormat()
	if body.CharFormat().FontPointSize() != 14 || doc.DefaultFont().Family() != a.FontFamily ||
		format.LineHeight2() <= initial.LineHeight2() || format.BottomMargin() >= initial.BottomMargin() {
		t.Fatalf("unexpected article typography: %q, %g pt, line %g, gap %g", doc.DefaultFont().Family(),
			body.CharFormat().FontPointSize(), format.LineHeight2(), format.BottomMargin())
	}
	if s.view.Viewport().Width() >= before || s.view.HorizontalScrollBar().Maximum() != 0 ||
		bar.Value() == 0 || s.current.read || !s.focusAction.IsChecked() {
		t.Fatal("reader width, scroll or preview state changed unexpectedly")
	}
	for _, theme := range []string{"Dark", "Light", "Sepia"} {
		a.Theme = theme
		s.applyAppearance(a)
		p := s.view.Palette()
		if (p.ColorWithCr(qt.QPalette__Base).Lightness() < p.ColorWithCr(qt.QPalette__Text).Lightness()) != (theme == "Dark") {
			t.Fatalf("wrong foreground or background for %s", theme)
		}
		if s.list.Palette().ColorWithCr(qt.QPalette__Base).Name() != background {
			t.Fatal("article theme leaked into timeline")
		}
	}
	s.resetSize.Trigger()
	if s.appearance.FontSize != 13 || s.appearance.Theme != "Sepia" || s.appearance.FontFamily != a.FontFamily {
		t.Fatal("reset text size changed other appearance settings")
	}
	s.applyAppearance(store.Appearance{FontSize: 99, Theme: "unknown", FontFamily: "missing-waraq-font"})
	if s.appearance != defaultAppearance() || s.view.Palette().ColorWithCr(qt.QPalette__Base).Name() != background {
		t.Fatal("invalid values should restore the desktop palette and default typography")
	}
	s.Close()
}
