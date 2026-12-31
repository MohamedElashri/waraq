package main

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/godbus/dbus/v5"
	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/reader"
)

func (s *shell) setupShare(open func(*qt.QUrl) bool) {
	menu := qt.NewQMenu4("Share", s.QWidget)
	s.share = menu
	menu.AddAction(s.copyLink)
	add := func(label string, fn func(string, string)) {
		a := qt.NewQAction5(label, menu.QObject)
		a.OnTriggered(func() {
			if item := s.current; item != nil && reader.WebLink(item.original) {
				title := strings.Join(strings.Fields(item.name), " ")
				fn(title, item.original)
			}
		})
		menu.AddAction(a)
	}
	copyText := func(text string) {
		qt.QGuiApplication_Clipboard().SetText(text)
		s.StatusBar().ShowMessage2("Article copied", 1500)
	}
	add("Copy Title and Link", func(title, link string) {
		copyText(title + "\n" + link)
	})
	add("Copy Markdown Link", func(title, link string) {
		title = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_").Replace(title)
		link = strings.NewReplacer("<", "%3C", ">", "%3E", " ", "%20").Replace(link)
		copyText("[" + title + "](<" + link + ">)")
	})
	menu.AddSeparator()
	add("Email Link...", func(title, link string) {
		query := url.Values{"subject": {title}, "body": {link}}
		draft := qt.NewQUrl3("mailto:?" + strings.ReplaceAll(query.Encode(), "+", "%20"))
		defer draft.Delete()
		if !open(draft) {
			s.StatusBar().ShowMessage2("Could not open an email draft. Try Copy Title and Link.", 4000)
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	s.OnDestroyed(cancel)
	add("Open With...", func(_, link string) {
		background(ctx, func(ctx context.Context) (struct{}, error) {
			return struct{}{}, chooseLinkApp(ctx, link)
		}, func(_ struct{}, err error) {
			if err != nil {
				s.StatusBar().ShowMessage2("App chooser unavailable. Try Copy Article Link.", 4000)
			}
		})
	})
}

// OpenURI only supports asking for an app from version 3 onwards. An
// older portal could silently hand the link to the default browser.
func chooseLinkApp(ctx context.Context, link string) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return err
	}
	portal := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	return requestChooser(ctx, portal, link)
}

func requestChooser(ctx context.Context, portal dbus.BusObject, link string) error {
	const iface = "org.freedesktop.portal.OpenURI"
	var version dbus.Variant
	if err := portal.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, iface, "version").Store(&version); err != nil {
		return err
	}
	if v, _ := version.Value().(uint32); v < 3 {
		return errors.New("app chooser unavailable")
	}
	options := map[string]dbus.Variant{"ask": dbus.MakeVariant(true)}
	return portal.CallWithContext(ctx, iface+".OpenURI", 0, "", link, options).Err
}
