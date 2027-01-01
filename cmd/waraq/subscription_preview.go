package main

import (
	"context"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/publicweb"
)

const subscriptionHint = "Changes apply immediately to your FreshRSS account."

func (s *shell) feedPreview(d *qt.QDialog, c *session, form *qt.QFormLayout,
	address *qt.QLineEdit, subscribe *qt.QPushButton, message *qt.QLabel,
	discover func(context.Context, string) ([]publicweb.Feed, error)) func() string {
	address.SetAccessibleName("Website or feed URL")
	address.SetPlaceholderText("https://example.org")
	preview := qt.NewQPushButton3("Pre&view")
	preview.SetAutoDefault(false)
	preview.SetEnabled(false)
	preview.SetToolTip("Look for feeds at this address. The website can see your IP address.")
	row := qt.NewQHBoxLayout2()
	row.AddWidget2(address.QWidget, 1)
	row.AddWidget(preview.QWidget)
	label := qt.NewQLabel3("Website or feed &URL")
	label.SetBuddy(address.QWidget)
	form.AddRow2(label.QWidget, row.QLayout)
	choices := qt.NewQComboBox2()
	choices.SetAccessibleName("Discovered feeds")
	choices.SetPlaceholderText("Choose a feed")
	choices.SetSizeAdjustPolicy(qt.QComboBox__AdjustToMinimumContentsLengthWithIcon)
	choices.SetMinimumContentsLength(20)
	form.AddRow3("Discovered &feed", choices.QWidget)
	resolvedURL := qt.NewQLineEdit2()
	resolvedURL.SetAccessibleName("Selected feed URL")
	resolvedURL.SetReadOnly(true)
	form.AddRow3("Feed URL", resolvedURL.QWidget)
	form.SetRowVisible2(choices.QWidget, false)
	form.SetRowVisible2(resolvedURL.QWidget, false)

	var feeds []publicweb.Feed
	var cancel context.CancelFunc
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	d.OnFinished(func(int) { stop() })
	d.OnDestroyed(stop)
	clear := func() {
		feeds = nil
		choices.Clear()
		resolvedURL.Clear()
		form.SetRowVisible2(choices.QWidget, false)
		form.SetRowVisible2(resolvedURL.QWidget, false)
	}
	choices.OnCurrentIndexChanged(func(i int) {
		selected := i >= 0 && i < len(feeds)
		if selected {
			resolvedURL.SetText(feeds[i].URL)
			resolvedURL.SetCursorPosition(0)
		} else {
			resolvedURL.Clear()
		}
		subscribe.SetEnabled(len(feeds) == 0 || selected)
	})
	address.OnTextChanged(func(text string) {
		stop()
		clear()
		preview.SetEnabled(strings.TrimSpace(text) != "")
		subscribe.SetEnabled(true)
		message.SetText(subscriptionHint)
	})
	preview.OnClicked(func() {
		raw := strings.TrimSpace(address.Text())
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		clear()
		if !publicweb.AllowedURL(raw) {
			message.SetText("Preview needs a public HTTPS website or feed URL.")
			return
		}
		if s.session != c || !c.canLoadRemote() {
			message.SetText("Reconnect to FreshRSS before changing feeds.")
			return
		}
		ctx, cancelRequest := context.WithCancel(c.ctx)
		cancel = cancelRequest
		preview.SetEnabled(false)
		subscribe.SetEnabled(false)
		message.SetText("Looking for feeds...")
		background(ctx, func(ctx context.Context) ([]publicweb.Feed, error) {
			return discover(ctx, raw)
		}, func(found []publicweb.Feed, err error) {
			stop()
			preview.SetEnabled(true)
			subscribe.SetEnabled(true)
			if s.session != c || !c.canLoadRemote() {
				message.SetText("Reconnect to FreshRSS before changing feeds.")
				return
			}
			if err != nil {
				message.SetText("Preview unavailable. You can enter a feed URL directly.")
				return
			}
			if len(found) == 0 {
				message.SetText("No feeds advertised at this address. Enter a feed URL to subscribe.")
				return
			}
			feeds = found
			for _, feed := range feeds {
				label := feed.Title
				if label == "" {
					label = feed.URL
				}
				choices.AddItem(label)
			}
			form.SetRowVisible2(choices.QWidget, true)
			form.SetRowVisible2(resolvedURL.QWidget, true)
			if len(feeds) == 1 {
				choices.SetCurrentIndex(0)
			} else {
				choices.SetCurrentIndex(-1)
				subscribe.SetEnabled(false)
			}
			message.SetText("Review the feed URL and folder before subscribing.")
			choices.SetFocus()
		})
	})
	return func() string {
		if len(feeds) == 0 {
			return address.Text()
		}
		if i := choices.CurrentIndex(); i >= 0 && i < len(feeds) {
			return feeds[i].URL
		}
		return ""
	}
}
