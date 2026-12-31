package main

import (
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func (s *shell) showAppearance() {
	d := qt.NewQDialog(s.QWidget)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Reader Appearance")
	unit := d.FontMetrics().LineSpacing()
	layout := qt.NewQVBoxLayout(d.QWidget)
	layout.SetContentsMargins(unit, unit, unit, unit)
	layout.SetSpacing(unit)
	row := qt.NewQHBoxLayout2()
	row.SetSpacing(unit)
	layout.AddLayout2(row.QLayout, 1)
	form := qt.NewQFormLayout2()
	form.SetFieldGrowthPolicy(qt.QFormLayout__AllNonFixedFieldsGrow)
	form.SetFormAlignment(qt.AlignTop)
	form.SetVerticalSpacing(unit)
	row.AddLayout(form.QLayout)

	choice := func(label string, options []string) *qt.QComboBox {
		box := qt.NewQComboBox2()
		box.SetAccessibleName(strings.ReplaceAll(label, "&", ""))
		box.AddItems(options)
		form.AddRow3(label, box.QWidget)
		return box
	}
	theme := choice("&Theme", themes)
	family := choice("&Font", append([]string{"System default"}, qt.QFontDatabase_Families()...))
	family.SetSizeAdjustPolicy(qt.QComboBox__AdjustToMinimumContentsLengthWithIcon)
	family.SetMinimumContentsLength(16)
	size := qt.NewQSpinBox2()
	size.SetRange(10, 22)
	size.SetSuffix(" pt")
	size.SetAccessibleName("Text size")
	form.AddRow3("Text &size", size.QWidget)
	line := choice("&Line spacing", spacings)
	paragraph := choice("&Paragraph spacing", spacings)
	width := choice("Maximum &width", widths)
	width.SetToolTip("The article fits the available space up to this width. Use F11 for more room.")

	preview := newReader(d.QWidget, func(*qt.QUrl) bool { return false })
	preview.SetAccessibleName("Article preview")
	preview.SetTabChangesFocus(true)
	preview.SetMinimumWidth(12 * unit)
	row.AddWidget2(preview.QWidget, 1)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Ok | qt.QDialogButtonBox__Cancel | qt.QDialogButtonBox__RestoreDefaults)
	buttons.OnAccepted(d.Accept)
	buttons.OnRejected(d.Reject)
	layout.AddWidget(buttons.QWidget)

	sample := article{
		feed: "Field Notes", name: "Listening to the lake", author: "Mira Bell",
		published: time.Date(2026, 5, 18, 6, 15, 0, 0, time.Local),
		html: `<p>At six the lake was still. From the pier, we could hear a bicycle bell on the far bank. Then the first ferry turned the corner.</p>
			<p>We marked the waterline in chalk and waited for the next crossing. With each pass, the water climbed a little higher up the steps.</p>`,
	}
	var draft store.Appearance
	preview.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		centerArticle(preview, draft)
	})
	refresh := func() {
		draft = store.Appearance{
			Theme: theme.CurrentText(), FontSize: size.Value(), LineSpacing: line.CurrentText(),
			ParagraphSpacing: paragraph.CurrentText(), ColumnWidth: width.CurrentText(),
		}
		if family.CurrentIndex() > 0 {
			draft.FontFamily = family.CurrentText()
		}
		setTypography(preview, draft)
		showArticle(preview, &sample)
	}
	fill := func(a store.Appearance) {
		theme.SetCurrentText(a.Theme)
		family.SetCurrentIndex(max(0, family.FindText(a.FontFamily)))
		size.SetValue(a.FontSize)
		line.SetCurrentText(a.LineSpacing)
		paragraph.SetCurrentText(a.ParagraphSpacing)
		width.SetCurrentText(a.ColumnWidth)
	}
	fill(s.appearance)
	refresh()
	for _, box := range []*qt.QComboBox{theme, family, line, paragraph, width} {
		box.OnCurrentIndexChanged(func(int) { refresh() })
	}
	size.OnValueChanged(func(int) { refresh() })
	buttons.Button(qt.QDialogButtonBox__RestoreDefaults).OnClicked(func() { fill(defaultAppearance()) })
	d.OnAccepted(func() { s.applyAppearance(draft) })
	fitWindow(d.QWidget, min(s.Width(), 60*unit), min(s.Height(), 31*unit))
	theme.SetFocus()
	d.Open()
}
