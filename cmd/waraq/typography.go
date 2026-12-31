package main

import (
	"fmt"
	"slices"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

var (
	themes   = []string{"System", "Light", "Dark", "Sepia"}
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
	a.Theme = validChoice(a.Theme, themes, defaults.Theme)
	a.LineSpacing = validChoice(a.LineSpacing, spacings, defaults.LineSpacing)
	a.ParagraphSpacing = validChoice(a.ParagraphSpacing, spacings, defaults.ParagraphSpacing)
	a.ColumnWidth = validChoice(a.ColumnWidth, widths, defaults.ColumnWidth)
	if a == s.appearance {
		return
	}
	s.appearance = a
	s.resetSize.SetIconText(fmt.Sprintf("%d pt", a.FontSize))
	s.larger.DefaultAction().SetEnabled(a.FontSize < 22)
	s.smaller.DefaultAction().SetEnabled(a.FontSize > 10)
	s.rerender()
}

// Reflow the current story without treating a style or byline change as navigation.
func (s *shell) rerender() {
	pos := s.scrollPosition()
	setTypography(s.view, s.appearance)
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
	centerArticle(view, a)
	linkStyle := articlePalette(view, a.Theme)
	palette := view.Palette()
	secondary := secondaryText(palette.ColorWithCr(qt.QPalette__Text), palette.ColorWithCr(qt.QPalette__Base))
	defer secondary.Delete()
	font := qt.NewQFont5(view.Font())
	defer font.Delete()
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
	height := sourceHeight(view, size)
	line := map[string]int{"Compact": 115, "Normal": 135, "Relaxed": 160}[a.LineSpacing]
	gap := map[string]int{"Compact": 7, "Normal": 14, "Relaxed": 22}[a.ParagraphSpacing] * size / 13
	doc.SetDefaultStyleSheet(fmt.Sprintf(`
		body { font-size: %dpt; }
		p, li, blockquote, div { line-height: %d%%; }
		p { margin: %dpx 0; }
		p.picture, div.picture { line-height: 100%%; }
		p.source, p.publisher { margin: 0 0 12px; line-height: 105%%; font-size: %dpt; font-weight: bold; }
		p.publisher { margin-bottom: %dpx; }
		span.byline { font-size: %dpt; font-weight: normal; }
		span.byline, p.published { color: %s; }
		hr { background-color: rgba(%d, %d, %d, 0.25); }
		h1 { font-size: %dpt; margin-top: 14px; margin-bottom: 5px; }
		p.published { margin: 0 0 %dpx; line-height: 115%%; font-size: %dpt; font-weight: 500; }
		h2 { font-size: %dpt; margin-top: 22px; }
		blockquote { margin: 16px 18px; font-style: italic; }
		code, pre { font-family: monospace; font-size: %dpt; white-space: pre-wrap; }
		th, td { padding: 4px 8px; }
		%s
	`, size, line, gap, max(10, size-1), 12+height, max(10, size-2), secondary.Name(),
		secondary.Red(), secondary.Green(), secondary.Blue(), size+9, 2*size, max(9, size-3), size+3, size-2, linkStyle))
}

func sourceHeight(view *qt.QTextBrowser, size int) int {
	face := view.Document().DefaultFont()
	face.SetPointSize(max(10, size-1))
	metrics := qt.NewQFontMetrics2(face, view.QPaintDevice)
	defer metrics.Delete()
	return metrics.Height()
}

// Set only the article's paper and ink. Keep native controls and selection
// colors, and adapt the desktop link hue to contrast with the chosen paper.
func articlePalette(view *qt.QTextBrowser, theme string) string {
	p := qt.NewQPalette()
	defer p.Delete()
	if theme == "System" {
		view.SetPalette(p)
		return ""
	}
	base := p.ColorWithCr(qt.QPalette__Base).Lightness()
	text := p.ColorWithCr(qt.QPalette__Text).Lightness()
	dark, light := min(base, text, 52), max(base, text, 225)
	hue := p.ColorWithCr(qt.QPalette__Link).HslHue()
	paper, ink := qt.QColor_FromHsl(0, 0, light), qt.QColor_FromHsl(0, 0, dark)
	link := qt.QColor_FromHsl(hue, 170, 76)
	switch theme {
	case "Dark":
		paper = qt.QColor_FromHsl(0, 0, max(30, dark))
		ink = qt.QColor_FromHsl(0, 0, min(235, light))
		link = qt.QColor_FromHsl(hue, 175, 192)
	case "Sepia":
		paper = qt.QColor_FromHsl(42, 155, min(232, light))
		ink = qt.QColor_FromHsl(30, 78, max(50, dark))
	}
	p.SetColor2(qt.QPalette__Base, paper)
	p.SetColor2(qt.QPalette__Text, ink)
	p.SetColor2(qt.QPalette__Link, link)
	view.SetPalette(p)
	return "a { color: " + link.Name() + "; }"
}
