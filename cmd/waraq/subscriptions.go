package main

import (
	"context"
	"errors"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/reader"
)

func (s *shell) sourceKey() string {
	a := s.current
	if a != nil {
		for _, f := range s.filters {
			if strings.HasPrefix(f.key, "feed:") && f.match(a) {
				return f.key
			}
		}
	}
	return ""
}

func (s *shell) subscriptionCommands(account *qt.QMenu) {
	manage := qt.NewQAction5("Manage Feeds...", account.QObject)
	manage.OnTriggered(func() { s.manageFeeds(s.filters[s.active].key) })
	account.AddAction(manage)
	s.tree.SetContextMenuPolicy(qt.CustomContextMenu)
	s.tree.OnCustomContextMenuRequested(func(pos *qt.QPoint) {
		key := ""
		if item := s.tree.ItemAt(pos); item != nil && item.Type() >= filterType {
			key = s.filters[item.Type()-filterType].key
		}
		m := qt.NewQMenu(s.tree.QWidget)

		add := qt.NewQAction5("Subscribe to Feed...", m.QObject)
		add.OnTriggered(func() { s.manageFeeds("") })
		m.AddAction(add)
		if strings.HasPrefix(key, "feed:") {
			edit := qt.NewQAction5("Manage Feed...", m.QObject)
			edit.OnTriggered(func() { s.manageFeeds(key) })
			m.AddAction(edit)
		}
		m.OnAboutToHide(m.DeleteLater)
		m.Popup(s.tree.Viewport().MapToGlobalWithQPoint(pos))
	})
}

func (s *shell) manageFeeds(key string) *qt.QDialog {
	c := s.session
	if c == nil || !c.canLoadRemote() {
		s.StatusBar().ShowMessage2("Connect to FreshRSS to manage feeds.", 3500)
		return nil
	}
	d := qt.NewQDialog(s.QWidget)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Manage Feeds")
	layout := qt.NewQVBoxLayout(d.QWidget)
	form := qt.NewQFormLayout2()
	form.SetRowWrapPolicy(qt.QFormLayout__WrapLongRows)
	subs := slices.Clone(c.subs)
	feeds := qt.NewQComboBox2()
	feeds.AddItem("New subscription")
	feeds.SetSizeAdjustPolicy(qt.QComboBox__AdjustToMinimumContentsLengthWithIcon)
	feeds.SetMinimumContentsLength(20)
	form.AddRow3("&Feed", feeds.QWidget)
	url := qt.NewQLineEdit2()
	url.SetPlaceholderText("https://example.org/feed.xml")
	form.AddRow3("&URL", url.QWidget)
	name := qt.NewQLineEdit2()
	name.SetPlaceholderText("Use the feed title")
	form.AddRow3("&Title", name.QWidget)
	folder := qt.NewQComboBox2()
	folder.SetEditable(true)
	folder.LineEdit().SetPlaceholderText("Default folder")
	folder.SetSizeAdjustPolicy(qt.QComboBox__AdjustToMinimumContentsLengthWithIcon)
	folder.AddItem("")
	for i, sub := range subs {
		title := sub.Title
		if sub.Folder != "" {
			title = sub.Folder + " / " + title
		}
		feeds.AddItem(title)
		if "feed:"+sub.ID == key {
			feeds.SetCurrentIndex(i + 1)
		}
		if folder.FindText(sub.Folder) < 0 {
			folder.AddItem(sub.Folder)
		}
	}
	form.AddRow3("F&older", folder.QWidget)
	layout.AddLayout(form.QLayout)
	message := qt.NewQLabel3("Changes apply immediately to your FreshRSS account.")
	message.SetWordWrap(true)
	layout.AddWidget(message.QWidget)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Save | qt.QDialogButtonBox__Cancel)
	remove := buttons.AddButton2("Unsubscribe...", qt.QDialogButtonBox__DestructiveRole)
	save := buttons.Button(qt.QDialogButtonBox__Save)
	layout.AddWidget(buttons.QWidget)
	selectFeed := func(i int) {
		form.SetRowVisible2(url.QWidget, i == 0)
		remove.SetVisible(i != 0)
		save.SetText("Subscribe")
		name.Clear()
		folder.SetEditText("")
		if i > 0 {
			save.SetText("Save")
			sub := subs[i-1]
			name.SetText(sub.Title)
			folder.SetEditText(sub.Folder)
		}
	}
	feeds.OnCurrentIndexChanged(selectFeed)
	selectFeed(feeds.CurrentIndex())
	apply := func(action string, sub freshrss.Subscription) {
		if s.session != c || !c.canLoadRemote() {
			message.SetText("Reconnect to FreshRSS before changing feeds.")
			return
		}
		if c.editing || c.syncing != nil || c.download != nil || c.busy || s.bulk.saving || c.failure != nil {
			message.SetText("Finish syncing before changing feeds.")
			return
		}
		if action == "unsubscribe" && s.pendingForFeed(sub.ID) {
			message.SetText("Sync or cancel pending changes for this feed first.")
			return
		}
		d.Accept()
		s.changeSubscription(action, sub)
	}
	remove.OnClicked(func() {
		sub := subs[feeds.CurrentIndex()-1]
		s.confirmAction("Manage Feeds", "Unsubscribe from "+sub.Title+"?", "FreshRSS will remove this feed and its articles from the server. Cached articles may remain on this device.", "Unsubscribe", func() { apply("unsubscribe", sub) })
	})
	buttons.OnRejected(d.Reject)
	buttons.OnAccepted(func() {
		sub := freshrss.Subscription{Title: strings.TrimSpace(name.Text()), Folder: strings.TrimSpace(folder.CurrentText())}
		if i := feeds.CurrentIndex(); i > 0 {
			sub.ID = subs[i-1].ID
			if sub.Title == "" {
				message.SetText("Enter a feed title.")
				return
			}
			apply("edit", sub)
			return
		}
		raw := strings.TrimSpace(url.Text())
		if !reader.WebLink(raw) {
			message.SetText("Enter an HTTP or HTTPS feed URL without credentials.")
			url.SetFocus()
			return
		}
		sub.ID = "feed/" + raw
		apply("subscribe", sub)
	})
	d.Resize(25*d.FontMetrics().Height(), d.SizeHint().Height())
	d.Open()
	if feeds.CurrentIndex() == 0 {
		url.SetFocus()
	} else {
		name.SetFocus()
	}
	return d
}

func (s *shell) pendingForFeed(id string) bool {
	pending := map[string]bool{}
	for _, e := range s.session.pending {
		pending[e.ID] = true
	}
	return slices.ContainsFunc(s.items, func(a article) bool { return a.feedID == id && pending[a.id] })
}

func (s *shell) changeSubscription(action string, sub freshrss.Subscription) {
	c := s.session
	client := c.client
	c.editing = true
	s.setStatus("Updating subscriptions...", true)
	s.syncButton.DefaultAction().SetEnabled(false)
	background(c.ctx, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, client.ChangeSubscription(ctx, action, sub)
	}, func(_ struct{}, err error) {
		c.editing = false
		if err != nil {
			if errors.Is(err, freshrss.ErrAuth) {
				c.syncFailure = err
				s.stopExpiredRequests(err)
			}
			s.runNext()
			s.StatusBar().ShowMessage2("Could not confirm the change. Sync and check your subscriptions.", 5000)
			return
		}
		s.syncNow()
	})
}
