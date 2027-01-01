package main

import (
	"fmt"
	"runtime"
	"slices"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

var (
	spacings = []string{"Compact", "Normal", "Relaxed"}
	widths   = []string{"Narrow", "Medium", "Wide"}
)

func defaultAppearance() store.Appearance {
	return store.Appearance{
		FontSize: 13, Theme: "System", LineSpacing: "Normal", ParagraphSpacing: "Normal", ColumnWidth: "Medium",
	}
}

func (s *shell) zoom(delta int) {
	a := s.appearance
	a.FontSize = min(22, max(10, a.FontSize+delta))
	s.applyAppearance(a)
}

func validChoice(value string, choices []string, fallback string) string {
	if slices.Contains(choices, value) {
		return value
	}
	return fallback
}

func (s *shell) applyAppearance(a store.Appearance) {
	defaults := defaultAppearance()
	if a.FontSize < 10 || a.FontSize > 22 {
		a.FontSize = defaults.FontSize
	}
	if a.FontFamily != "" && !qt.QFontDatabase_HasFamily(a.FontFamily) {
		a.FontFamily = ""
	}
	if a.ArabicFontFamily != "" && !slices.Contains(qt.QFontDatabase_WritingSystemsWithFamily(a.ArabicFontFamily), qt.QFontDatabase__Arabic) {
		a.ArabicFontFamily = ""
	}
	if a.InterfaceFont != "" && !qt.QFontDatabase_HasFamily(a.InterfaceFont) {
		a.InterfaceFont = ""
	}
	if a.InterfaceSize <= interfaceSizeDefault || a.InterfaceSize > interfaceSizeMax {
		a.InterfaceSize = 0
	}
	if _, ok := accentHue(a.AccentColor); !ok {
		a.AccentColor = ""
	}
	if replacement, ok := legacyThemeNames[a.Theme]; ok {
		a.Theme = replacement
	}
	a.Theme = validChoice(a.Theme, themes, defaults.Theme)
	a.LineSpacing = validChoice(a.LineSpacing, spacings, defaults.LineSpacing)
	a.ParagraphSpacing = validChoice(a.ParagraphSpacing, spacings, defaults.ParagraphSpacing)
	a.ColumnWidth = validChoice(a.ColumnWidth, widths, defaults.ColumnWidth)
	if a == s.appearance {
		return
	}
	themeChanged := a.Theme != s.appearance.Theme || a.AccentColor != s.appearance.AccentColor
	fontChanged := a.InterfaceFont != s.appearance.InterfaceFont || a.InterfaceSize != s.appearance.InterfaceSize
	s.appearance = a
	if themeChanged {
		s.setAppTheme(a.Theme, a.AccentColor)
	}
	if fontChanged {
		s.setInterfaceFont(a.InterfaceFont, a.InterfaceSize)
	}
	s.resetSize.SetIconText(fmt.Sprintf("%d pt", a.FontSize))
	s.larger.DefaultAction().SetEnabled(a.FontSize < 22)
	s.smaller.DefaultAction().SetEnabled(a.FontSize > 10)
	s.rerender()
}

// Reflow the current story without treating a style or byline change as navigation.
func (s *shell) rerender() {
	pos := s.scrollPosition()
	// Qt may deliver the inherited widget palette change after this reflow.
	// The application palette already contains the newly applied colors.
	setTypographyWithPalette(s.view, s.appearance, qt.QGuiApplication_Palette())
	s.render()
	if pos.Max > 0 {
		s.scrollToPosition(pos)
	}
}

// Keep the scrollbar at the edge even when the column is narrower than the pane.
func centerArticle(view *qt.QTextBrowser, a store.Appearance) {
	units := 48
	switch a.ColumnWidth {
	case "Narrow":
		units = 32
	case "Wide":
		units = 60
	}
	unit := view.FontMetrics().Height()
	measure := units * unit * a.FontSize / 13
	margin := max(0, (view.Width()-measure)/2)
	if current := view.ViewportMargins(); margin != current.Left() {
		view.SetViewportMargins(margin, 0, margin, 0)
	}
	// On narrow panes give long headlines more room before splitting words.
	padding := 2 * unit
	if view.Width() < 32*unit {
		padding = unit
	}
	if doc := view.Document(); doc.DocumentMargin() != float64(padding) {
		doc.SetDocumentMargin(float64(padding))
	}
}

func setTypography(view *qt.QTextBrowser, a store.Appearance) {
	setTypographyWithPalette(view, a, view.Palette())
}

func setTypographyWithPalette(view *qt.QTextBrowser, a store.Appearance, palette *qt.QPalette) {
	defer runtime.KeepAlive(palette)
	font := readerWidgetFont(view)
	defer font.Delete()
	centerArticle(view, a)
	linkStyle := ""
	if a.Theme != "System" || a.AccentColor != "" {
		linkStyle = "a { color: " + palette.ColorWithCr(qt.QPalette__Link).Name() + "; }"
	}
	ink, paper := palette.ColorWithCr(qt.QPalette__Text), palette.ColorWithCr(qt.QPalette__Base)
	secondary := secondaryText(ink, paper)
	defer secondary.Delete()
	accent := headlineLink(palette.ColorWithCr(qt.QPalette__Link), ink, paper)
	defer accent.Delete()
	if a.FontFamily != "" {
		font.SetFamily(a.FontFamily)
	}
	// Keep the chosen face first. Prefer Naskh fallbacks for missing
	// Arabic glyphs so Qt has room to shape stacked vowel marks.
	font.SetFamilies(append(font.Families(), "Noto Naskh Arabic", "Amiri"))
	size := a.FontSize
	// Qt resolves h1 to twice the document's default font even when
	// the character format reports the explicit CSS point size.
	font.SetPointSizeF(float64(size+9) / 2)
	doc := view.Document()
	doc.SetDefaultFont(font)
	line := map[string]int{"Compact": 115, "Normal": 135, "Relaxed": 160}[a.LineSpacing]
	gap := map[string]int{"Compact": 7, "Normal": 14, "Relaxed": 22}[a.ParagraphSpacing] * size / 13
	doc.SetDefaultStyleSheet(fmt.Sprintf(`
		body { font-size: %dpt; }
		p, li, blockquote, div { line-height: %d%%; }
		p { margin: %dpx 0; }
		p.picture, div.picture { line-height: 100%%; }
		p.publisher { margin: 0 0 4px; line-height: 115%%; font-size: %dpt; font-weight: 500; }
		p.publisher, p.publisher a, p.published { color: %s; }
		hr { background-color: rgba(%d, %d, %d, 0.25); }
		h1 { font-size: %dpt; margin-top: 14px; margin-bottom: 5px; }
		.article-header h1 { margin-top: 4px; }
		.article-header h1 a { color: %s; text-decoration: none; }
		p.published { margin: 0 0 %dpx; line-height: 115%%; font-size: %dpt; font-weight: 500; }
		h2 { font-size: %dpt; margin-top: 22px; }
		blockquote { margin: 16px 18px; font-style: italic; }
		code, pre { font-family: monospace; font-size: %dpt; white-space: pre-wrap; }
		th, td { padding: 4px 8px; }
		%s
	`, size, line, gap, max(10, size-1), secondary.Name(),
		secondary.Red(), secondary.Green(), secondary.Blue(), size+9, accent.Name(), 2*size, max(9, size-3), size+3, size-2, linkStyle))
}

func headlineLink(link, ink, paper *qt.QColor) *qt.QColor {
	// Give linked titles a gentler version of the active link color.
	if hue := link.HslHue(); hue >= 0 {
		color := qt.NewQColor()
		color.SetHsl(hue, min(link.HslSaturation(), 150), (2*link.Lightness()+ink.Lightness())/3)
		fg := luminance(color.Red(), color.Green(), color.Blue())
		bg := luminance(paper.Red(), paper.Green(), paper.Blue())
		if max(fg, bg)+0.05 >= 4.5*(min(fg, bg)+0.05) {
			return color
		}
		color.Delete()
	}
	return secondaryText(ink, paper)
}

func sourceHeight(view *qt.QTextBrowser, size int) int {
	face := view.Document().DefaultFont()
	face.SetPointSize(max(10, size-1))
	metrics := qt.NewQFontMetrics2(face, view.QPaintDevice)
	defer metrics.Delete()
	return metrics.Height()
}
