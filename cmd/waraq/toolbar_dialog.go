package main

import (
	"slices"

	qt "github.com/mappu/miqt/qt6"
)

type toolbarChoice struct {
	id, label string
	hidden    bool
}

type toolbarOptions struct {
	compact        bool
	widthPercent   int
	hiddenControls []string
}

const minToolbarWidthPercent = 25

func toolbarWidthPercent(width int) int {
	if width < minToolbarWidthPercent || width > 100 {
		return 100
	}
	return width
}

// Both toolbar commands and smart feeds support keyboard reordering and
// visibility changes. Keep focus and movement behavior identical.
func orderedListDialog(parent *qt.QWidget, title, description, name string) (*qt.QDialog, *qt.QVBoxLayout, *qt.QListWidget) {
	d := qt.NewQDialog(parent)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle(title)
	unit := d.FontMetrics().LineSpacing()
	layout := qt.NewQVBoxLayout(d.QWidget)
	layout.SetContentsMargins(unit, unit, unit, unit)
	layout.SetSpacing(unit / 2)
	hint := qt.NewQLabel3(description)
	hint.SetWordWrap(true)
	layout.AddWidget(hint.QWidget)

	row := qt.NewQHBoxLayout2()
	layout.AddLayout2(row.QLayout, 1)
	list := qt.NewQListWidget2()
	list.SetAccessibleName(name)
	row.AddWidget2(list.QWidget, 1)

	moves := qt.NewQVBoxLayout2()
	row.AddLayout(moves.QLayout)
	move := func(label, icon string, delta int) *qt.QPushButton {
		button := qt.NewQPushButton4(qt.QIcon_FromTheme(icon), label)
		button.SetAutoDefault(false)
		button.OnClicked(func() {
			i := list.CurrentRow()
			if i < 0 || i+delta < 0 || i+delta >= list.Count() {
				return
			}
			list.InsertItem(i+delta, list.TakeItem(i))
			list.SetCurrentRow(i + delta)
			list.SetFocus()
		})
		moves.AddWidget(button.QWidget)
		return button
	}
	up := move("Move &Up", "go-up", -1)
	down := move("Move &Down", "go-down", 1)
	moves.AddStretch()
	list.OnCurrentRowChanged(func(i int) {
		up.SetEnabled(i > 0)
		down.SetEnabled(i >= 0 && i < list.Count()-1)
	})
	return d, layout, list
}

func orderButtons(d *qt.QDialog, layout *qt.QVBoxLayout, reset func()) {
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Ok | qt.QDialogButtonBox__Cancel | qt.QDialogButtonBox__RestoreDefaults)
	buttons.OnAccepted(d.Accept)
	buttons.OnRejected(d.Reject)
	buttons.Button(qt.QDialogButtonBox__RestoreDefaults).OnClicked(reset)
	layout.AddWidget(buttons.QWidget)
}

func configureToolbar(parent *qt.QWidget, current, defaults []toolbarChoice, options toolbarOptions, apply func([]toolbarChoice, toolbarOptions)) *qt.QDialog {
	d, layout, list := orderedListDialog(parent, "Configure Toolbar",
		"Check the commands to show. Search and Menu stay on the right.", "Toolbar commands")
	unit := d.FontMetrics().LineSpacing()

	form := qt.NewQFormLayout2()
	style := qt.NewQComboBox2()
	style.SetAccessibleName("Button style")
	style.AddItems([]string{"Adaptive labels", "Compact icons"})
	form.AddRow3("Button &style", style.QWidget)
	width := qt.NewQSpinBox2()
	width.SetAccessibleName("Toolbar width")
	width.SetRange(minToolbarWidthPercent, 100)
	width.SetSingleStep(5)
	width.SetSuffix("%")
	width.SetToolTip("Percentage of the window width. Search and Menu always have room.")
	form.AddRow3("Toolbar &width", width.QWidget)
	controls := qt.NewQHBoxLayout2()
	controlIDs := []string{"library", "share", "images", "subscribe"}
	checks := []*qt.QCheckBox{
		qt.NewQCheckBox3("&Library toggle"),
		qt.NewQCheckBox3("Share &article"),
		qt.NewQCheckBox3("Article &images"),
		qt.NewQCheckBox3("Show Add &Feeds in Library"),
	}
	for _, check := range checks[:3] {
		controls.AddWidget(check.QWidget)
	}
	form.AddRow4("Also show", controls.QLayout)
	form.AddRowWithWidget(checks[3].QWidget)
	layout.AddLayout(form.QLayout)

	fill := func(choices []toolbarChoice, options toolbarOptions) {
		list.Clear()
		for _, choice := range choices {
			item := qt.NewQListWidgetItem7(choice.label, list)
			id := qt.NewQVariant14(choice.id)
			item.SetData(int(qt.UserRole), id)
			id.Delete()
			if choice.hidden {
				item.SetCheckState(qt.Unchecked)
			} else {
				item.SetCheckState(qt.Checked)
			}
		}
		list.SetCurrentRow(0)
		style.SetCurrentIndex(0)
		if options.compact {
			style.SetCurrentIndex(1)
		}
		width.SetValue(toolbarWidthPercent(options.widthPercent))
		for i, id := range controlIDs {
			checks[i].SetChecked(!slices.Contains(options.hiddenControls, id))
		}
		list.SetFocus()
	}
	orderButtons(d, layout, func() { fill(defaults, toolbarOptions{}) })
	d.OnAccepted(func() {
		result := make([]toolbarChoice, list.Count())
		for i := range result {
			item := list.Item(i)
			result[i] = toolbarChoice{
				id: item.Data(int(qt.UserRole)).ToString(), label: item.Text(),
				hidden: item.CheckState() == qt.Unchecked,
			}
		}
		options := toolbarOptions{
			compact: style.CurrentIndex() == 1, widthPercent: width.Value(), hiddenControls: []string{},
		}
		for i, id := range controlIDs {
			if !checks[i].IsChecked() {
				options.hiddenControls = append(options.hiddenControls, id)
			}
		}
		apply(result, options)
	})
	d.Resize(min(parent.Width(), 30*unit), min(parent.Height(), 26*unit))
	fill(current, options)
	d.Open()
	return d
}
