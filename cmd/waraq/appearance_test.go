package main

import (
	"slices"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func checkAppearance(t *testing.T) {
	checkInterfaceAppearance(t)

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
	desktop := qt.NewQPalette7(qt.QGuiApplication_Palette())
	defer desktop.Delete()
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
		qt.QCoreApplication_ProcessEvents()
		p := qt.QGuiApplication_Palette()
		if (p.ColorWithCr(qt.QPalette__Base).Lightness() < p.ColorWithCr(qt.QPalette__Text).Lightness()) != (theme == "Dark") {
			t.Fatalf("wrong foreground or background for %s", theme)
		}
		checkThemeWidgets(t, s, p)
		date := s.view.Document().Find(s.current.published.Local().Format("2 Jan 2006, 15:04"))
		color := date.CharFormat().Foreground().Color().Name()
		releaseCursor(date)
		secondary := secondaryText(p.ColorWithCr(qt.QPalette__Text), p.ColorWithCr(qt.QPalette__Base))
		want := secondary.Name()
		secondary.Delete()
		if color != want {
			t.Errorf("%s article date uses %s, want %s", theme, color, want)
		}
	}
	s.resetSize.Trigger()
	if s.appearance.FontSize != 13 || s.appearance.Theme != "Sepia" || s.appearance.FontFamily != a.FontFamily {
		t.Fatal("reset text size changed other appearance settings")
	}
	s.applyAppearance(store.Appearance{FontSize: 99, Theme: "unknown", FontFamily: "missing-waraq-font"})
	qt.QCoreApplication_ProcessEvents()
	if s.appearance != defaultAppearance() || qt.QCoreApplication_TestAttribute(qt.AA_SetPalette) {
		t.Fatal("invalid values should restore the desktop palette and default typography")
	}
	checkThemeWidgets(t, s, desktop)

	// Choosing a draft theme on the preview must leave existing windows alone.
	preview := newReader(s.QWidget, func(*qt.QUrl) bool { return false })
	setPreviewTheme(preview, "Dark", "")
	if p := preview.Palette(); p.ColorWithCr(qt.QPalette__Base).Lightness() >= p.ColorWithCr(qt.QPalette__Text).Lightness() {
		t.Fatal("the draft preview did not use the dark palette")
	}
	checkThemeWidgets(t, s, desktop)

	a = defaultAppearance()
	a.Theme = "Dark"
	s.applyAppearance(a)
	setPreviewTheme(preview, "System", "")
	if preview.Palette().ColorWithCr(qt.QPalette__Base).Name() != desktop.ColorWithCr(qt.QPalette__Base).Name() {
		t.Fatal("the System preview inherited the applied dark palette")
	}
	s.applyAppearance(defaultAppearance())
	preview.Delete()
	s.Close()
}

func checkInterfaceAppearance(t *testing.T) {
	t.Helper()
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	s.search.SetText("waterline")
	system := qt.QApplication_Font()
	desktop := qt.NewQPalette7(qt.QGuiApplication_Palette())
	defer desktop.Delete()

	a := defaultAppearance()
	for _, family := range qt.QFontDatabase_Families() {
		if qt.QFontDatabase_IsFixedPitch(family) && family != system.Family() {
			a.InterfaceFont = family
			break
		}
	}
	if a.InterfaceFont == "" {
		t.Fatal("install a fixed-width font to test the interface font picker")
	}
	a.InterfaceSize, a.AccentColor = 16, "amber"
	s.applyAppearance(a)
	qt.QCoreApplication_ProcessEvents()
	for _, w := range []*qt.QWidget{s.QWidget, s.list.QWidget, s.tools.bar.QWidget, s.signIn.QWidget} {
		font := w.Font()
		if font.Family() != a.InterfaceFont || font.PointSize() != a.InterfaceSize {
			t.Errorf("%s interface font is %q at %d pt, want %q at %d pt",
				w.MetaObject().ClassName(), font.Family(), font.PointSize(), a.InterfaceFont, a.InterfaceSize)
		}
	}
	doc := s.view.Document()
	body := doc.Find("waterline")
	defer releaseCursor(body)
	if body.IsNull() || doc.DefaultFont().Family() != system.Family() || body.CharFormat().FontPointSize() != float64(a.FontSize) {
		t.Fatalf("interface font changed article typography: %q at %g pt", doc.DefaultFont().Family(), body.CharFormat().FontPointSize())
	}

	palette := qt.QGuiApplication_Palette()
	bg, fg := palette.ColorWithCr(qt.QPalette__Highlight), palette.ColorWithCr(qt.QPalette__HighlightedText)
	background, foreground := luminance(bg.Red(), bg.Green(), bg.Blue()), luminance(fg.Red(), fg.Green(), fg.Blue())
	amber, _ := accentHue(a.AccentColor)
	if bg.HslHue() != amber || (max(background, foreground)+0.05)/(min(background, foreground)+0.05) < 4.5 {
		t.Fatal("amber accent did not supply a contrasting selection color")
	}
	all := palette.ColorWithCr(qt.QPalette__Highlight).Name()
	preview := newReader(s.QWidget, func(*qt.QUrl) bool { return false })
	defer preview.Delete()
	setPreviewTheme(preview, "Dark", "purple")
	purple, _ := accentHue("purple")
	if got := preview.Palette().ColorWithCr(qt.QPalette__Highlight).HslHue(); got != purple {
		t.Errorf("preview accent hue = %d, want %d", got, purple)
	}
	if qt.QGuiApplication_Palette().ColorWithCr(qt.QPalette__Highlight).Name() != all {
		t.Fatal("draft accent changed the application palette")
	}
	a = defaultAppearance()
	a.InterfaceFont, a.InterfaceSize, a.AccentColor = "missing-waraq-font", 99, "unknown"
	s.applyAppearance(a)
	qt.QCoreApplication_ProcessEvents()
	if s.appearance != defaultAppearance() || s.Font().Family() != system.Family() || s.Font().PointSize() != system.PointSize() {
		t.Fatal("invalid interface settings should restore the desktop font")
	}
	if s.Palette().ColorWithCr(qt.QPalette__Highlight).Name() != desktop.ColorWithCr(qt.QPalette__Highlight).Name() {
		t.Fatal("interface defaults did not restore the desktop accent")
	}
	s.Close()
}

func checkThemeWidgets(t *testing.T, s *shell, palette *qt.QPalette) {
	t.Helper()
	for _, w := range []*qt.QWidget{s.QWidget, s.list.QWidget, s.view.QWidget, s.tools.bar.QWidget, s.menu.QWidget, s.signIn.QWidget} {
		for _, role := range []qt.QPalette__ColorRole{qt.QPalette__Base, qt.QPalette__Window, qt.QPalette__ButtonText} {
			got := w.Palette().ColorWithCr(role).Name()
			want := palette.ColorWithCr(role).Name()
			if w == s.list.QWidget && (role == qt.QPalette__Base || role == qt.QPalette__Window) {
				paper, window := palette.ColorWithCr(qt.QPalette__Base), palette.ColorWithCr(qt.QPalette__Window)
				mid := qt.NewQColor3((paper.Red()+window.Red())/2, (paper.Green()+window.Green())/2, (paper.Blue()+window.Blue())/2)
				want = mid.Name()
				mid.Delete()
			}
			if got != want {
				t.Errorf("%s palette role %d is %s, want %s", w.MetaObject().ClassName(), role, got, want)
			}
		}
	}
}
