package main

import (
	"slices"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/reader"
	"waraq/internal/store"
)

func (s *shell) readerSettings(page *qt.QVBoxLayout, theme *qt.QComboBox, unit int,
	withInterface func(store.Appearance) store.Appearance, changed func()) (func() store.Appearance, *qt.QCheckBox, func()) {
	tabs := qt.NewQTabWidget2()
	tabs.SetAccessibleName("Reading settings sections")
	page.AddWidget2(tabs.QWidget, 1)
	textPanel := qt.NewQWidget2()
	textLayout := qt.NewQVBoxLayout(textPanel)
	tabs.AddTab(textPanel, "Typography")
	behaviorPanel := qt.NewQWidget2()
	behaviorLayout := qt.NewQVBoxLayout(behaviorPanel)
	tabs.AddTab(behaviorPanel, "Article behavior")

	form := settingsForm(textLayout, unit)
	family := settingsFontChoice(form, "Latin &font", "System default", qt.QFontDatabase_Families())
	arabic := settingsFontChoice(form, "A&rabic font", "Automatic", qt.QFontDatabase_FamiliesWithWritingSystem(qt.QFontDatabase__Arabic))
	arabic.SetToolTip("Use this font for Arabic script in articles.")
	size := qt.NewQSpinBox2()
	size.SetRange(10, 22)
	size.SetSuffix(" pt")
	size.SetAccessibleName("Text size")
	form.AddRow3("Text &size", size.QWidget)
	line := settingsChoice(form, "&Line spacing", spacings, s.appearance.LineSpacing)
	paragraph := settingsChoice(form, "&Paragraph spacing", spacings, s.appearance.ParagraphSpacing)
	width := settingsChoice(form, "Maximum &width", widths, s.appearance.ColumnWidth)
	width.SetToolTip("The article fits the available space up to this width.")
	alignments := []string{"", "left", "center", "right", "justify"}
	alignment := settingsChoice(form, "Text &alignment", []string{"Automatic", "Left", "Center", "Right", "Justified"}, "")
	alignment.SetCurrentIndex(max(0, slices.Index(alignments, s.appearance.TextAlignment)))
	behavior := settingsForm(behaviorLayout, unit)
	defaultView := settingsChoice(behavior, "Default article &view", []string{"Feed article", "Prefer saved Reader View"}, "")
	defaultView.SetToolTip("Show Reader View for newly selected articles when its text is already saved on this device.")
	if s.appearance.DefaultReaderView == savedReaderView {
		defaultView.SetCurrentIndex(1)
	}
	links := settingsChoice(behavior, "Link &clicks", []string{"Open in browser", "Copy address"}, "")
	if s.appearance.LinkAction == copyReaderLink {
		links.SetCurrentIndex(1)
	}
	details := settingsCheck(behavior, "Show author and publication &date", !s.appearance.HideArticleDetails)
	markRead := settingsCheck(behavior, "Mark &read when leaving an article", s.readOnLeave.IsChecked())
	markRead.SetEnabled(s.readOnLeave.IsEnabled())
	if !s.readOnLeave.IsEnabled() {
		settingsHint(behavior, "Connect a FreshRSS account to change automatic read marking.")
	}
	behaviorLayout.AddStretch()

	preview := newReader(nil, func(*qt.QUrl) bool { return false })
	preview.SetAccessibleName("Article preview")
	preview.SetFocusPolicy(qt.NoFocus)
	preview.SetFrameShape(qt.QFrame__StyledPanel)
	preview.SetMinimumHeight(8 * unit)
	textLayout.AddWidget2(preview.QWidget, 1)
	const sample = `<h1>Listening to the lake</h1>
		<p>At six the lake was still. From the pier, we could hear a bicycle bell on the far bank.</p>
		<p dir="rtl">على ضفاف البحيرة، نقرأ أخبار الصباح في Waraq قبل وصول العبارة.</p>`

	values := func() store.Appearance {
		a := store.Appearance{Theme: theme.CurrentText(), FontSize: size.Value(), LineSpacing: line.CurrentText(),
			ParagraphSpacing: paragraph.CurrentText(), ColumnWidth: width.CurrentText(),
			TextAlignment: alignments[alignment.CurrentIndex()], HideArticleDetails: !details.IsChecked()}
		if family.CurrentIndex() > 0 {
			a.FontFamily = family.CurrentText()
		}
		if arabic.CurrentIndex() > 0 {
			a.ArabicFontFamily = arabic.CurrentText()
		}
		if defaultView.CurrentIndex() == 1 {
			a.DefaultReaderView = savedReaderView
		}
		if links.CurrentIndex() == 1 {
			a.LinkAction = copyReaderLink
		}
		return withInterface(a)
	}
	refresh := func() {
		a := values()
		setPreviewTheme(preview, a.Theme, a.AccentColor)
		setTypography(preview, a)
		renderReaderHTML(preview, sample, reader.Header{BodyAlignment: a.TextAlignment}, a.ArabicFontFamily, nil)
	}
	fill := func(a store.Appearance) {
		family.SetCurrentIndex(max(0, family.FindText(a.FontFamily)))
		arabic.SetCurrentIndex(max(0, arabic.FindText(a.ArabicFontFamily)))
		size.SetValue(a.FontSize)
		line.SetCurrentText(a.LineSpacing)
		paragraph.SetCurrentText(a.ParagraphSpacing)
		width.SetCurrentText(a.ColumnWidth)
		alignment.SetCurrentIndex(max(0, slices.Index(alignments, a.TextAlignment)))
	}
	fill(s.appearance)
	refresh()
	preview.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		centerArticle(preview, values())
	})
	for _, box := range []*qt.QComboBox{theme, family, arabic, line, paragraph, width, alignment} {
		box.OnCurrentIndexChanged(func(int) { refresh(); changed() })
	}
	for _, box := range []*qt.QComboBox{defaultView, links} {
		box.OnCurrentIndexChanged(func(int) { changed() })
	}
	details.OnToggled(func(bool) { changed() })
	size.OnValueChanged(func(int) { refresh(); changed() })
	settingsButton(form, "", "Restore Text &Defaults", func() { fill(defaultAppearance()) })
	return values, markRead, refresh
}
