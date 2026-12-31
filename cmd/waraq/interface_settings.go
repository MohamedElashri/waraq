package main

import (
	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

const (
	interfaceSizeDefault = 7
	interfaceSizeMax     = 22
)

var interfaceFont struct {
	owner   *shell
	desktop *qt.QFont
}

var accentPresets = []struct {
	label, value string
	hue          int
}{
	{"Blue", "blue", 210},
	{"Teal", "teal", 174},
	{"Green", "green", 123},
	{"Amber", "amber", 39},
	{"Purple", "purple", 280},
}

func accentHue(value string) (int, bool) {
	for _, accent := range accentPresets {
		if value == accent.value {
			return accent.hue, true
		}
	}
	return 0, false
}

func (s *shell) interfaceSettings(form *qt.QFormLayout, changed func()) func(store.Appearance) store.Appearance {
	font := settingsChoice(form, "Interface &font", append([]string{"Desktop default"}, qt.QFontDatabase_Families()...), "")
	font.SetSizeAdjustPolicy(qt.QComboBox__AdjustToMinimumContentsLengthWithIcon)
	font.SetMinimumContentsLength(16)
	font.SetCurrentIndex(max(0, font.FindText(s.appearance.InterfaceFont)))

	size := qt.NewQSpinBox2()
	size.SetRange(interfaceSizeDefault, interfaceSizeMax)
	size.SetSpecialValueText("Desktop default")
	size.SetSuffix(" pt")
	size.SetValue(max(interfaceSizeDefault, s.appearance.InterfaceSize))
	size.SetAccessibleName("Interface size")
	form.AddRow3("Interface si&ze", size.QWidget)

	accentOptions := []string{"Desktop default"}
	for _, accent := range accentPresets {
		accentOptions = append(accentOptions, accent.label)
	}
	accent := settingsChoice(form, "Accent &color", accentOptions, "Desktop default")
	swatch := qt.NewQPixmap2(14, 14)
	defer swatch.Delete()
	color := qt.NewQColor()
	defer color.Delete()
	for i, preset := range accentPresets {
		color.SetHsl(preset.hue, 170, 110)
		swatch.FillWithFillColor(color)
		icon := qt.NewQIcon2(swatch)
		accent.SetItemIcon(i+1, icon)
		icon.Delete()
		if s.appearance.AccentColor == preset.value {
			accent.SetCurrentIndex(i + 1)
		}
	}

	font.OnCurrentIndexChanged(func(int) { changed() })
	size.OnValueChanged(func(int) { changed() })
	accent.OnCurrentIndexChanged(func(int) { changed() })
	return func(a store.Appearance) store.Appearance {
		a.InterfaceFont, a.InterfaceSize, a.AccentColor = "", 0, ""
		if font.CurrentIndex() > 0 {
			a.InterfaceFont = font.CurrentText()
		}
		if size.Value() > interfaceSizeDefault {
			a.InterfaceSize = size.Value()
		}
		if i := accent.CurrentIndex(); i > 0 {
			a.AccentColor = accentPresets[i-1].value
		}
		return a
	}
}

func (s *shell) setInterfaceFont(family string, size int) {
	if family == "" && size == 0 {
		s.releaseInterfaceFont()
		return
	}
	if interfaceFont.desktop == nil {
		interfaceFont.desktop = qt.NewQFont5(qt.QApplication_Font())
	}
	interfaceFont.owner = s
	font := qt.NewQFont5(interfaceFont.desktop)
	defer font.Delete()
	if family != "" {
		font.SetFamily(family)
	}
	if size > 0 {
		font.SetPointSize(size)
	}
	qt.QApplication_SetFont(font)
}

func (s *shell) releaseInterfaceFont() {
	if interfaceFont.owner != s {
		return
	}
	desktop := interfaceFont.desktop
	interfaceFont.owner, interfaceFont.desktop = nil, nil
	defer desktop.Delete()
	qt.QApplication_SetFont(desktop)
}

func readerWidgetFont(view *qt.QTextBrowser) *qt.QFont {
	if interfaceFont.desktop != nil {
		// QTextEdit updates its document font on inherited font changes.
		// Keep the reader on the desktop font while the application font
		// is overridden, and apply the separate reading font afterward.
		font := qt.NewQFont5(interfaceFont.desktop)
		font.SetFamilies(font.Families())
		if size := font.PointSizeF(); size > 0 {
			font.SetPointSizeF(size)
		} else if size := font.PixelSize(); size > 0 {
			font.SetPixelSize(size)
		}
		view.SetFont(font)
		return font
	}
	if view.TestAttribute(qt.WA_SetFont) {
		font := qt.NewQFont()
		defer font.Delete()
		font.SetResolveMask(0)
		view.SetFont(font)
	}
	return qt.NewQFont5(qt.QApplication_Font())
}
