package main

import (
	"runtime"
	"slices"

	qt "github.com/mappu/miqt/qt6"
)

type themePreset struct {
	name                  string
	paper, ink, selection uint
}

var lightThemePresets = []themePreset{
	{"Porcelain", 0xf7f9fb, 0x29323c, 0x426583},
	{"Parchment", 0xf8f1de, 0x453724, 0x795425},
	{"Sandstone", 0xf6e9db, 0x4b3b34, 0x895d46},
	{"Sage", 0xeaf3e7, 0x2c4134, 0x3d7050},
	{"Sea Glass", 0xe5f4f1, 0x24413d, 0x2b706b},
	{"Glacier", 0xe6f0fa, 0x283c53, 0x416aa0},
	{"Iris", 0xeeeaf9, 0x3f3358, 0x675598},
	{"Rosewater", 0xfaebf0, 0x503544, 0x8b4e6f},
	{"Peach", 0xfcece4, 0x56392c, 0x9a543b},
	{"Lemon", 0xf8f4dc, 0x443d25, 0x766128},
}

var darkThemePresets = []themePreset{
	{"Ink", 0x191c24, 0xe4e9f2, 0x8ca3d1},
	{"Graphite", 0x242629, 0xe8ebee, 0xb9bdc7},
	{"Midnight", 0x161e33, 0xdde7ff, 0x85a9ed},
	{"Deep Sea", 0x152a30, 0xd5efed, 0x62b9b8},
	{"Forest", 0x192a24, 0xdfede4, 0x81b89b},
	{"Moss", 0x25291c, 0xe9edd6, 0xb3bb75},
	{"Aubergine", 0x261e34, 0xede3f7, 0xbd9bdf},
	{"Plum", 0x30202a, 0xf2e2eb, 0xd395bd},
	{"Oxblood", 0x311e24, 0xf6e2e5, 0xdc98a2},
	{"Espresso", 0x2d211b, 0xf0e2d7, 0xd7ad87},
}

var (
	lightThemeNames = themeNames(lightThemePresets)
	darkThemeNames  = themeNames(darkThemePresets)
	themePresets    = slices.Concat(lightThemePresets, darkThemePresets)
	themes          = slices.Concat([]string{"System", "Light", "Dark", "Sepia"}, lightThemeNames, darkThemeNames)
)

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
	if i := slices.IndexFunc(themePresets, func(p themePreset) bool { return p.name == theme }); i >= 0 {
		preset := themePresets[i]
		surface.SetRgbWithRgb(preset.paper)
		ink.SetRgbWithRgb(preset.ink)
		hue, saturation, paperLevel = surface.HslHue(), surface.HslSaturation(), surface.Lightness()
		inkHue, inkSaturation, textLevel = ink.HslHue(), ink.HslSaturation(), ink.Lightness()
		if paperLevel < textLevel {
			shade = 1
		}
		link.SetRgbWithRgb(preset.selection)
		setSelectionColors(palette, link)
	}

	button := paperLevel + shade*12
	for _, entry := range []struct {
		role      qt.QPalette__ColorRole
		lightness int
	}{
		{qt.QPalette__Base, paperLevel},
		{qt.QPalette__Window, paperLevel + shade*8},
		{qt.QPalette__Button, button},
		{qt.QPalette__AlternateBase, paperLevel + shade*14},
		{qt.QPalette__Light, button + 15},
		{qt.QPalette__Midlight, paperLevel + shade*23},
		{qt.QPalette__Mid, button - 18},
		{qt.QPalette__Dark, button - 34},
		{qt.QPalette__Shadow, button - 48},
		{qt.QPalette__ToolTipBase, paperLevel + shade*8},
	} {
		surface.SetHsl(hue, saturation, min(255, max(0, entry.lightness)))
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
