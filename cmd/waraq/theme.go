package main

import (
	"runtime"
	"slices"

	qt "github.com/mappu/miqt/qt6"
)

type themePreset struct {
	name                          string
	paper, chrome, ink, selection uint
}

var lightThemePresets = []themePreset{
	{"Paper", 0xfcfcfd, 0xeff1f4, 0x202431, 0x3458a8},
	{"Cloud", 0xf5f7fb, 0xe9edf4, 0x222936, 0x3e5b97},
	{"Fog", 0xf1f3f4, 0xe4e9ec, 0x252e34, 0x2a5f75},
	{"Quiet Gray", 0xf8f8f6, 0xebebe8, 0x2a2a27, 0x515e72},
	{"Linen", 0xf8f4eb, 0xeae5da, 0x2b2a25, 0x725335},
	{"Newsprint", 0xf1ede3, 0xe8e3d8, 0x302b25, 0x5d5847},
	{"Ivory", 0xfffcf4, 0xf2eee3, 0x302a20, 0x76511d},
	{"Mist", 0xf4f7f5, 0xe8eeeb, 0x242e29, 0x326250},
	{"Heather", 0xf7f6fa, 0xeeebf1, 0x2a2633, 0x614886},
	{"Rose Slate", 0xfaf7f7, 0xf0ebec, 0x30272a, 0x88435b},
}

var darkThemePresets = []themePreset{
	{"Graphite", 0x1d2024, 0x16181b, 0xe1e4e8, 0x9cb5e7},
	{"Carbon", 0x151619, 0x101114, 0xebebed, 0xb1aedf},
	{"Obsidian", 0x101012, 0x191a1e, 0xe6e7eb, 0xa1b4d3},
	{"Slate", 0x202732, 0x171e26, 0xe4e8ef, 0x9cbde7},
	{"Midnight", 0x161d2a, 0x111623, 0xe2e9f7, 0x93baff},
	{"Dusk", 0x24232c, 0x1d1925, 0xeee8f4, 0xc4afe3},
	{"Deep Teal", 0x172327, 0x132023, 0xdfecea, 0x8fc5bb},
	{"Pine", 0x1c2520, 0x16201c, 0xe1eae2, 0xa4c19d},
	{"Soot", 0x232320, 0x1b1b19, 0xe7e3d9, 0xbfbca4},
	{"Cocoa", 0x28221e, 0x201b17, 0xece1d7, 0xd2ba9c},
}

var (
	lightThemeNames = themeNames(lightThemePresets)
	darkThemeNames  = themeNames(darkThemePresets)
	themePresets    = slices.Concat(lightThemePresets, darkThemePresets)
	themes          = slices.Concat([]string{"System", "Light", "Dark", "Sepia"}, lightThemeNames, darkThemeNames)
)

// Replaced preset names can still appear in saved appearance preferences.
var legacyThemeNames = map[string]string{
	"Porcelain": "Paper",
	"Parchment": "Linen",
	"Sandstone": "Newsprint",
	"Sage":      "Mist",
	"Sea Glass": "Fog",
	"Glacier":   "Cloud",
	"Iris":      "Heather",
	"Rosewater": "Rose Slate",
	"Peach":     "Ivory",
	"Lemon":     "Quiet Gray",
	"Ink":       "Carbon",
	"Deep Sea":  "Deep Teal",
	"Forest":    "Pine",
	"Moss":      "Soot",
	"Aubergine": "Dusk",
	"Plum":      "Dusk",
	"Oxblood":   "Cocoa",
	"Espresso":  "Cocoa",
}

func themeNames(presets []themePreset) []string {
	names := make([]string, len(presets))
	for i, preset := range presets {
		names[i] = preset.name
	}
	return names
}

var appTheme struct {
	owner    *shell
	base     *qt.QPalette
	tooltips *qt.QPalette
}

var changingAppTheme bool

func (s *shell) setAppTheme(theme, accent string) {
	if theme == "System" && accent == "" {
		s.releaseAppPalette()
		return
	}
	if appTheme.base == nil {
		appTheme.base = qt.NewQPalette7(qt.QGuiApplication_Palette())
		appTheme.tooltips = qt.NewQPalette7(qt.QToolTip_Palette())
	}
	appTheme.owner = s
	palette := themePalette(appTheme.base, theme, accent)
	defer palette.Delete()
	changingAppTheme = true
	defer func() { changingAppTheme = false }()
	qt.QApplication_SetPalette(palette)
	qt.QToolTip_SetPalette(palette)
}

func (s *shell) releaseAppTheme() {
	s.releaseAppPalette()
	s.releaseInterfaceFont()
}

func (s *shell) releaseAppPalette() {
	if appTheme.owner != s {
		return
	}
	base, tooltips := appTheme.base, appTheme.tooltips
	appTheme.owner, appTheme.base, appTheme.tooltips = nil, nil, nil
	defer base.Delete()
	defer tooltips.Delete()

	// Clearing the resolve mask lets Qt use the current desktop palette,
	// including any desktop theme change made while an override was active.
	desktop := qt.NewQPalette()
	defer desktop.Delete()
	desktop.SetResolveMask(0)
	changingAppTheme = true
	defer func() { changingAppTheme = false }()
	qt.QApplication_SetPalette(desktop)
	qt.QToolTip_SetPalette(tooltips)
}

func setPreviewTheme(view *qt.QTextBrowser, theme, accent string) {
	base := appTheme.base
	if base == nil {
		base = qt.QGuiApplication_Palette()
	}
	defer runtime.KeepAlive(base)
	if theme == "System" && appTheme.base != nil {
		// The draft follows the desktop even when the Settings dialog
		// currently inherits an explicit app theme.
		desktop := qt.NewQPalette7(base)
		defer desktop.Delete()
		for group := qt.QPalette__Active; group < qt.QPalette__NColorGroups; group++ {
			for role := qt.QPalette__WindowText; role < qt.QPalette__NColorRoles; role++ {
				if role != qt.QPalette__NoRole {
					desktop.SetBrush2(group, role, base.Brush(group, role))
				}
			}
		}
		base = desktop
	}
	palette := themePalette(base, theme, accent)
	defer palette.Delete()
	view.SetPalette(palette)
}

func themePalette(base *qt.QPalette, theme, accent string) *qt.QPalette {
	defer runtime.KeepAlive(base)
	palette := qt.NewQPalette7(base)
	if theme == "System" {
		applyAccent(palette, accent)
		return palette
	}

	paperLevel := base.ColorWithCr(qt.QPalette__Base).Lightness()
	textLevel := base.ColorWithCr(qt.QPalette__Text).Lightness()
	dark, light := min(paperLevel, textLevel, 52), max(paperLevel, textLevel, 225)
	hue, saturation := 0, 0
	inkHue, inkSaturation := 0, 0
	paperLevel, textLevel = light, dark
	shade := -1
	linkHue, linkLevel := base.ColorWithCr(qt.QPalette__Link).HslHue(), 76
	switch theme {
	case "Dark":
		paperLevel, textLevel = max(30, dark), min(235, light)
		shade = 1
		linkLevel = 192
	case "Sepia":
		hue, saturation = 42, 155
		inkHue, inkSaturation = 30, 78
		paperLevel, textLevel = min(232, light), max(50, dark)
	}
	if linkHue < 0 {
		linkHue = 210
	}

	surface := qt.NewQColor()
	defer surface.Delete()
	ink := qt.NewQColor()
	defer ink.Delete()
	link := qt.NewQColor()
	defer link.Delete()
	link.SetHsl(linkHue, 170, linkLevel)
	chromeHue, chromeSaturation, chromeLevel := hue, saturation, paperLevel+shade*8
	if i := slices.IndexFunc(themePresets, func(p themePreset) bool { return p.name == theme }); i >= 0 {
		preset := themePresets[i]
		surface.SetRgbWithRgb(preset.paper)
		ink.SetRgbWithRgb(preset.ink)
		hue, saturation, paperLevel = surface.HslHue(), surface.HslSaturation(), surface.Lightness()
		inkHue, inkSaturation, textLevel = ink.HslHue(), ink.HslSaturation(), ink.Lightness()
		if paperLevel < textLevel {
			shade = 1
		}
		surface.SetRgbWithRgb(preset.chrome)
		chromeHue, chromeSaturation, chromeLevel = surface.HslHue(), surface.HslSaturation(), surface.Lightness()
		link.SetRgbWithRgb(preset.selection)
		setSelectionColors(palette, link)
	}

	surface.SetHsl(hue, saturation, paperLevel)
	palette.SetColor2(qt.QPalette__Base, surface)
	surface.SetHsl(hue, saturation, min(255, max(0, paperLevel+shade*14)))
	palette.SetColor2(qt.QPalette__AlternateBase, surface)

	button := chromeLevel + shade*4
	for _, entry := range []struct {
		role      qt.QPalette__ColorRole
		lightness int
	}{
		{qt.QPalette__Window, chromeLevel},
		{qt.QPalette__Button, button},
		{qt.QPalette__Light, button + 15},
		{qt.QPalette__Midlight, chromeLevel + shade*15},
		{qt.QPalette__Mid, button - 18},
		{qt.QPalette__Dark, button - 34},
		{qt.QPalette__Shadow, button - 48},
		{qt.QPalette__ToolTipBase, chromeLevel},
	} {
		surface.SetHsl(chromeHue, chromeSaturation, min(255, max(0, entry.lightness)))
		palette.SetColor2(entry.role, surface)
	}

	ink.SetHsl(inkHue, inkSaturation, textLevel)
	paper := palette.ColorWithCr(qt.QPalette__Base)
	muted := secondaryText(ink, paper)
	defer muted.Delete()
	// Mix toward the background to keep disabled text muted on tinted themes.
	disabled := qt.NewQColor3((ink.Red()+paper.Red())/2, (ink.Green()+paper.Green())/2, (ink.Blue()+paper.Blue())/2)
	defer disabled.Delete()
	for _, role := range []qt.QPalette__ColorRole{qt.QPalette__Text, qt.QPalette__WindowText, qt.QPalette__ButtonText} {
		palette.SetColor2(role, ink)
		palette.SetColor(qt.QPalette__Disabled, role, disabled)
	}
	palette.SetColor2(qt.QPalette__PlaceholderText, muted)
	palette.SetColor(qt.QPalette__Disabled, qt.QPalette__PlaceholderText, disabled)
	palette.SetColor2(qt.QPalette__ToolTipText, ink)

	palette.SetColor2(qt.QPalette__Link, link)
	palette.SetColor2(qt.QPalette__LinkVisited, link)
	applyAccent(palette, accent)
	return palette
}

func applyAccent(palette *qt.QPalette, value string) {
	hue, ok := accentHue(value)
	if !ok {
		return
	}
	highlight := qt.NewQColor()
	defer highlight.Delete()
	highlight.SetHsl(hue, 170, 110)
	setSelectionColors(palette, highlight)

	linkLevel := 65
	if palette.ColorWithCr(qt.QPalette__Base).Lightness() < palette.ColorWithCr(qt.QPalette__Text).Lightness() {
		linkLevel = 192
	}
	link := qt.NewQColor()
	defer link.Delete()
	link.SetHsl(hue, 170, linkLevel)
	palette.SetColor2(qt.QPalette__Link, link)
	palette.SetColor2(qt.QPalette__LinkVisited, link)
}

func setSelectionColors(palette *qt.QPalette, highlight *qt.QColor) {
	ink := qt.NewQColor2(qt.White)
	defer ink.Delete()
	// Choose whichever of white or black has more contrast with the accent.
	luma := luminance(highlight.Red(), highlight.Green(), highlight.Blue())
	if (luma+0.05)/0.05 > 1.05/(luma+0.05) {
		ink.SetRgb(0, 0, 0)
	}
	for _, group := range []qt.QPalette__ColorGroup{qt.QPalette__Active, qt.QPalette__Inactive} {
		palette.SetColor(group, qt.QPalette__Highlight, highlight)
		palette.SetColor(group, qt.QPalette__HighlightedText, ink)
	}
}
