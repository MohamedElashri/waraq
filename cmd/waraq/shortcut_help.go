package main

import qt "github.com/mappu/miqt/qt6"

func (s *shell) shortcutHelp() {
	d := qt.NewQDialog(s.QWidget)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Keyboard Shortcuts")
	unit := d.FontMetrics().LineSpacing()
	outer := qt.NewQVBoxLayout(d.QWidget)
	outer.SetContentsMargins(unit, unit, unit, unit)
	outer.SetSpacing(unit)
	content := qt.NewQWidget2()
	layout := qt.NewQGridLayout(content)
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetHorizontalSpacing(2 * unit)
	layout.SetVerticalSpacing(unit)

	group := func(row, column int, title string, bindings [][2]string) {
		grid := qt.NewQGridLayout2()
		grid.SetHorizontalSpacing(unit)
		grid.SetVerticalSpacing(unit / 2)
		grid.SetColumnMinimumWidth(0, d.FontMetrics().HorizontalAdvance("Ctrl++ or Ctrl+="))
		grid.SetColumnStretch(1, 1)
		label := qt.NewQLabel3(title)
		heading(label)
		grid.AddWidget3(label.QWidget, 0, 0, 1, 2)
		for i, binding := range bindings {
			keys, action := binding[0], binding[1]
			grid.AddWidget2(qt.NewQLabel3(keys).QWidget, i+1, 0)
			grid.AddWidget2(qt.NewQLabel3(action).QWidget, i+1, 1)
		}
		layout.AddLayout3(grid.QLayout, row, column, qt.AlignTop)
	}
	group(0, 0, "Navigation", [][2]string{
		{"Ctrl+F", "Search articles"},
		{"Ctrl+K", "Jump to feed or folder"},
		{"Ctrl+PgUp / PgDown", "Previous or next unread feed"},
		{"Alt+Down", "Search options while typing"},
		{"Alt+Left / Right", "Back or forward in history"},
		{"F9", "Show or hide the library"},
		{"F11", "Toggle reading mode"},
		{"Escape", "Close find, exit mode, clear group or search"},
		{"Left / Right", "Move between panes"},
		{"Up / Down", "Move through the article list"},
		{"Enter", "Open the selected article"},
		{"Shift+F10", "Article or selection menu"},
	})
	group(0, 1, "Article list and reader", [][2]string{
		{"Space", "Scroll or go to next unread"},
		{"N", "Next unread in this view"},
		{"J / K", "Next or previous article"},
		{"Ctrl+A", "Select all timeline results"},
		{"Shift+Up / Down", "Extend selection"},
		{"M", "Mark read or unread"},
		{"S", "Star or unstar"},
		{"O", "Open original in browser"},
		{"Ctrl+Shift+C", "Copy article link"},
	})
	group(1, 0, "Application", [][2]string{
		{"Ctrl+Z", "Undo read or star change"},
		{"Ctrl+R", "Reconnect or retry"},
		{"F5", "Sync now when signed in"},
		{"F10", "Application menu"},
		{"F1", "Keyboard shortcuts"},
		{"Ctrl+Q", "Quit Waraq"},
	})
	group(1, 1, "Reader", [][2]string{
		{"Ctrl+Shift+F", "Find in article"},
		{"F3 / Shift+F3", "Next or previous match"},
		{"Ctrl+,", "Reader appearance"},
		{"Ctrl+Shift+R", "Toggle Reader View"},
		{"Ctrl+I", "Load or stop article images"},
		{"Ctrl++ or Ctrl+=", "Larger text"},
		{"Ctrl+-", "Smaller text"},
		{"Ctrl+0", "Reset to 13 pt"},
	})

	scroll := qt.NewQScrollArea2()
	scroll.SetFrameShape(qt.QFrame__NoFrame)
	scroll.SetWidgetResizable(true)
	scroll.SetWidget(content)
	scroll.SetFocusPolicy(qt.StrongFocus)
	scroll.SetAccessibleName("Keyboard shortcuts")
	outer.AddWidget2(scroll.QWidget, 1)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Close)
	buttons.OnRejected(d.Reject)
	outer.AddWidget(buttons.QWidget)

	// Fit the full grid when possible, keeping Close outside the scroll area.
	screen := s.Screen().AvailableGeometry()
	grid := content.SizeHint()
	width := grid.Width() + 2*unit
	height := grid.Height() + buttons.SizeHint().Height() + 3*unit
	if height > screen.Height()*9/10 {
		width += scroll.VerticalScrollBar().SizeHint().Width()
	}
	d.Resize(min(width, screen.Width()*19/20), min(height, screen.Height()*9/10))
	scroll.SetFocus()
	d.Open()
}
