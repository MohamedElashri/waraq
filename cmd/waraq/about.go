package main

import (
	"html"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/update"
)

func (s *shell) showAbout(open func(*qt.QUrl) bool) {
	box := qt.NewQMessageBox6(qt.QMessageBox__NoIcon, "About Waraq", "<b>Waraq</b> "+html.EscapeString(version), qt.QMessageBox__Close, s.QWidget)
	box.SetAttribute(qt.WA_DeleteOnClose)
	extent := box.Style().PixelMetric(qt.QStyle__PM_MessageBoxIconSize, nil, box.QWidget)
	size := qt.NewQSize2(extent, extent)
	defer size.Delete()
	box.SetIconPixmap(s.WindowIcon().Pixmap3(size, box.DevicePixelRatioF()))
	box.SetInformativeText("A native FreshRSS reader for Linux.\n\n" +
		"Maintained by Mohamed Elashri\nCopyright 2026 Waraq contributors\nGPL-3.0-or-later")
	link := func(label, address string) {
		box.AddButton2(label, qt.QMessageBox__ActionRole).OnClicked(func() {
			url := qt.NewQUrl3(address)
			defer url.Delete()
			if !open(url) {
				s.StatusBar().ShowMessage2("Could not open "+address+" in your browser.", 6000)
			}
		})
	}
	project := strings.TrimSuffix(update.Releases, "/releases")
	link("Project on GitHub", project)
	link("Report a Bug", project+"/issues")
	box.SetDefaultButtonWithButton(qt.QMessageBox__Close)
	box.Open()
}
