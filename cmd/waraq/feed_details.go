package main

import (
	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/opml"
)

func (s *shell) addFeedDetails(form *qt.QFormLayout) func(freshrss.Subscription, bool) {
	add := func(label, title, action string, use func(string)) func(string, bool) {
		value := qt.NewQLineEdit2()
		value.SetAccessibleName(label)
		value.SetReadOnly(true)
		value.SetPlaceholderText("Unavailable")
		button := qt.NewQPushButton3(title)
		button.SetAccessibleName(action)
		button.SetToolTip(action)
		button.SetAutoDefault(false)
		button.OnClicked(func() { use(value.Text()) })
		row := qt.NewQHBoxLayout2()
		row.AddWidget2(value.QWidget, 1)
		row.AddWidget(button.QWidget)
		form.AddRow4(label, row.QLayout)
		return func(address string, visible bool) {
			if opml.URLKey(address) == "" {
				address = ""
			}
			value.SetText(address)
			value.SetCursorPosition(0)
			button.SetEnabled(address != "")
			form.SetRowVisible3(row.QLayout, visible)
		}
	}
	feedAddress := add("RSS URL", "Copy", "Copy Feed URL", func(address string) {
		qt.QGuiApplication_Clipboard().SetText(address)
		s.StatusBar().ShowMessage2("Feed URL copied", 2000)
	})
	website := add("Publisher website", "Open", "Open Website", func(address string) {
		url := qt.NewQUrl3(address)
		defer url.Delete()
		if !s.openLink(url) {
			s.StatusBar().ShowMessage2("Could not open the publisher website.", 4000)
		}
	})
	return func(sub freshrss.Subscription, visible bool) {
		feedAddress(subscriptionAddress(sub), visible)
		website(sub.WebsiteURL, visible)
	}
}
