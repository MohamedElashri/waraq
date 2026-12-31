package main

import (
	"runtime"

	qt "github.com/mappu/miqt/qt6"
)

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
	paperLevel, textLevel = light, dark
	shade := -1
	linkLevel := 76
	switch theme {
	case "Dark":
		paperLevel, textLevel = max(30, dark), min(235, light)
		shade = 1
		linkLevel = 192
	case "Sepia":
		hue, saturation = 42, 155
		paperLevel, textLevel = min(232, light), max(50, dark)
	}

	button := paperLevel + shade*12
	surface := qt.NewQColor()
	defer surface.Delete()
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

	inkHue, inkSaturation := 0, 0
	if theme == "Sepia" {
		inkHue, inkSaturation = 30, 78
	}
	ink := qt.NewQColor()
	defer ink.Delete()
	ink.SetHsl(inkHue, inkSaturation, textLevel)
	muted := secondaryText(ink, palette.ColorWithCr(qt.QPalette__Base))
	defer muted.Delete()
	disabled := qt.NewQColor()
	defer disabled.Delete()
	disabled.SetHsl(inkHue, inkSaturation, (textLevel+paperLevel)/2)
	for _, role := range []qt.QPalette__ColorRole{qt.QPalette__Text, qt.QPalette__WindowText, qt.QPalette__ButtonText} {
		palette.SetColor2(role, ink)
		palette.SetColor(qt.QPalette__Disabled, role, disabled)
	}
	palette.SetColor2(qt.QPalette__PlaceholderText, muted)
	palette.SetColor(qt.QPalette__Disabled, qt.QPalette__PlaceholderText, disabled)
	palette.SetColor2(qt.QPalette__ToolTipText, ink)

	linkHue := base.ColorWithCr(qt.QPalette__Link).HslHue()
	if linkHue < 0 {
		linkHue = 210
	}
	link := qt.NewQColor()
	defer link.Delete()
	link.SetHsl(linkHue, 170, linkLevel)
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
