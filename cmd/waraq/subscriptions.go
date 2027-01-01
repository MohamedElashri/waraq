package main

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/publicweb"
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

func (s *shell) setupLibraryHeader(layout *qt.QVBoxLayout, unit int) {
	s.libraryHeader = qt.NewQWidget(s.libraryPane)
	line := qt.NewQHBoxLayout(s.libraryHeader)
	line.SetContentsMargins(unit/2, 0, unit/4, 0)
	label := qt.NewQLabel3("Library")
	heading(label)
	line.AddWidget(label.QWidget)
	line.AddStretch()

	s.subscribe = s.actionTool("Subscribe to Feed...", "Add or manage feeds", s.symbol("list-add"), func() {
		s.manageFeeds("", true)
	})
	s.subscribe.DefaultAction().SetEnabled(false)
	s.subscribe.SetAccessibleName("Add or manage feeds")
	s.subscribe.SetToolButtonStyle(qt.ToolButtonIconOnly)
	line.AddWidget(s.subscribe.QWidget)
	layout.AddWidget(s.libraryHeader)
}

func (s *shell) subscriptionCommands(account *qt.QMenu) {
	add := s.subscribe.DefaultAction()
	account.AddAction(add)
	manage := qt.NewQAction5("Manage Feeds...", account.QObject)
	manage.OnTriggered(func() { s.manageFeeds(s.filters[s.active].key, false) })
	account.AddAction(manage)
	addMenu := qt.NewQMenu(s.subscribe.QWidget)
	addMenu.AddAction(add)
	addMenu.AddAction(manage)
	s.subscribe.SetMenu(addMenu)
	s.subscribe.SetPopupMode(qt.QToolButton__InstantPopup)
	s.subscribe.OnInitStyleOption(func(base func(*qt.QStyleOptionToolButton), option *qt.QStyleOptionToolButton) {
		base(option)
		// Draw the plus and chevron together while Qt handles the menu and button states.
		option.SetFeatures(option.Features() &^ qt.QStyleOptionToolButton__HasMenu)
		option.SetIcon(*s.symbol("list-add-menu"))
		size := option.IconSize()
		size.SetWidth(size.Height() * 3 / 2)
		option.SetIconSize(*size)
		runtime.KeepAlive(size)
	})
	remove := qt.NewQAction5("Unsubscribe from Feed...", account.QObject)
	remove.OnTriggered(func() { s.unsubscribeFeed(s.filters[s.active].key) })
	account.AddAction(remove)
	s.opmlCommands(account)
	account.OnAboutToShow(func() {
		_, subscribed := s.subscriptionForKey(s.filters[s.active].key)
		remove.SetEnabled(subscribed && s.session.canLoadRemote())
	})

	popup := func(item *qt.QTreeWidgetItem, global *qt.QPoint) {
		c := s.session
		key := s.libraryKey(item)
		folder, isFolder := strings.CutPrefix(key, "folder:")
		_, subscribed := s.subscriptionForKey(key)
		if c == nil || !isFolder && !subscribed {
			return
		}
		m := qt.NewQMenu(s.tree.QWidget)
		if isFolder {
			add := m.AddActionWithText("Add Feed to This Folder...")
			add.SetIcon(s.symbol("list-add"))
			add.SetEnabled(c.canLoadRemote())
			add.OnTriggered(func() {
				if s.session == c {
					s.feedDialog("", "", folder, publicweb.FindFeeds)
				}
			})
		} else {
			edit := m.AddActionWithText("Manage Feed...")
			edit.OnTriggered(func() { s.manageFeeds(key, false) })
			s.feedMoveMenu(m, key)
			s.automaticReaderAction(m, key)
			s.muteFeedNotificationsAction(m, key)
			m.AddSeparator()
			remove := m.AddActionWithText("Unsubscribe...")
			remove.OnTriggered(func() { s.unsubscribeFeed(key) })
			remove.SetEnabled(c.canLoadRemote())
		}
		m.OnAboutToHide(m.DeleteLater)
		m.Popup(global)
	}
	keyboard := func() {
		item := s.tree.CurrentItem()
		if item == nil {
			return
		}
		s.tree.ScrollToItem(item)
		pos := s.tree.VisualItemRect(item).Center()
		popup(item, s.tree.Viewport().MapToGlobalWithQPoint(pos))
	}
	s.tree.OnContextMenuEvent(func(_ func(*qt.QContextMenuEvent), e *qt.QContextMenuEvent) {
		if e.Reason() == qt.QContextMenuEvent__Keyboard {
			keyboard()
			return
		}
		popup(s.tree.ItemAt(e.Pos()), e.GlobalPos())
	})
	context := qt.NewQAction4(s.tree.QObject)
	shortcut(context, "Shift+F10")
	context.SetShortcutContext(qt.WidgetShortcut)
	context.OnTriggered(keyboard)
	s.tree.AddAction(context)
}

func (s *shell) subscriptionForKey(key string) (freshrss.Subscription, bool) {
	if id, feed := strings.CutPrefix(key, "feed:"); feed && s.session != nil {
		for _, sub := range s.session.subs {
			if id == sub.ID {
				return sub, true
			}
		}
	}
	return freshrss.Subscription{}, false
}

func (s *shell) manageFeeds(key string, subscribeOnly bool) *qt.QDialog {
	if subscribeOnly {
		return s.feedDialog("", "", "", publicweb.FindFeeds)
	}
	return s.feedDialog(key, "", "", nil)
}

func (s *shell) feedDialog(key, initialURL, initialFolder string, discover func(context.Context, string) ([]publicweb.Feed, error)) *qt.QDialog {
	c := s.session
	subscribeOnly := discover != nil
	if c == nil || !c.canLoadRemote() && (subscribeOnly || len(c.subs) == 0) {
		s.StatusBar().ShowMessage2("Connect to FreshRSS to manage feeds.", 3500)
		return nil
	}
	online := c.canLoadRemote()
	d := qt.NewQDialog(s.QWidget)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Manage Feeds")
	if subscribeOnly {
		d.SetWindowTitle("Subscribe to Feed")
	} else if !online {
		d.SetWindowTitle("Feed Details")
	}
	layout := qt.NewQVBoxLayout(d.QWidget)
	form := qt.NewQFormLayout2()
	form.SetRowWrapPolicy(qt.QFormLayout__WrapLongRows)
	subs := slices.Clone(c.subs)
	feeds := qt.NewQComboBox2()
	firstFeed := 0
	if online {
		feeds.AddItem("New subscription")
		firstFeed = 1
	}
	feeds.SetSizeAdjustPolicy(qt.QComboBox__AdjustToMinimumContentsLengthWithIcon)
	feeds.SetMinimumContentsLength(20)
	form.AddRow3("&Feed", feeds.QWidget)
	form.SetRowVisible2(feeds.QWidget, !subscribeOnly)
	url := qt.NewQLineEdit2()
	message := qt.NewQLabel3(subscriptionHint)
	message.SetWordWrap(true)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Save | qt.QDialogButtonBox__Cancel)
	remove := buttons.AddButton2("Unsubscribe...", qt.QDialogButtonBox__DestructiveRole)
	save := buttons.Button(qt.QDialogButtonBox__Save)
	feedURL := url.Text
	var details func(freshrss.Subscription, bool)
	if subscribeOnly {
		feedURL = s.feedPreview(d, c, form, url, save, message, discover)
	} else {
		url.SetAccessibleName("Feed URL")
		url.SetPlaceholderText("https://example.org/feed.xml")
		form.AddRow3("Feed &URL", url.QWidget)
		details = s.addFeedDetails(form)
	}
	name := qt.NewQLineEdit2()
	name.SetPlaceholderText("Use the feed title")
	form.AddRow3("&Title", name.QWidget)
	folder := qt.NewQComboBox2()
	folder.SetAccessibleName("Folder")
	folder.SetEditable(true)
	folder.LineEdit().SetPlaceholderText("Default folder")
	folder.SetSizeAdjustPolicy(qt.QComboBox__AdjustToMinimumContentsLengthWithIcon)
	folder.AddItem("")
	for i, sub := range subs {
		if !subscribeOnly {
			title := sub.Title
			if sub.Folder != "" {
				title = sub.Folder + " / " + title
			}
			feeds.AddItem(title)
			if "feed:"+sub.ID == key {
				feeds.SetCurrentIndex(i + firstFeed)
			}
		}
		if folder.FindText(sub.Folder) < 0 {
			folder.AddItem(sub.Folder)
		}
	}
	form.AddRow3("F&older", folder.QWidget)
	if !online {
		name.SetReadOnly(true)
		folder.SetEnabled(false)
		message.SetText("Connect to FreshRSS to change this subscription.")
		save.Hide()
		buttons.Button(qt.QDialogButtonBox__Cancel).SetText("Close")
	}
	layout.AddLayout(form.QLayout)
	layout.AddWidget(message.QWidget)
	layout.AddWidget(buttons.QWidget)
	selectFeed := func(i int) {
		index := i - firstFeed
		existing := !subscribeOnly && index >= 0 && index < len(subs)
		if !subscribeOnly {
			form.SetRowVisible2(url.QWidget, !existing)
		}
		remove.SetVisible(existing && online)
		save.SetText("Subscribe")
		name.Clear()
		folder.SetEditText(initialFolder)
		var sub freshrss.Subscription
		if existing {
			save.SetText("Save")
			sub = subs[index]
			name.SetText(sub.Title)
			folder.SetEditText(sub.Folder)
		}
		if details != nil {
			details(sub, existing)
		}
	}
	feeds.OnCurrentIndexChanged(selectFeed)
	selectFeed(feeds.CurrentIndex())
	apply := func(action string, sub freshrss.Subscription) {
		if problem := s.subscriptionProblem(c, action, sub); problem != "" {
			message.SetText(problem)
			return
		}
		d.Accept()
		s.changeSubscription(action, sub)
	}
	remove.OnClicked(func() {
		i := feeds.CurrentIndex() - firstFeed
		if !online || i < 0 || i >= len(subs) {
			return
		}
		sub := subs[i]
		if problem := s.subscriptionProblem(c, "unsubscribe", sub); problem != "" {
			message.SetText(problem)
			return
		}
		confirmUnsubscribe(d.QWidget, sub, func() { apply("unsubscribe", sub) })
	})
	buttons.OnRejected(d.Reject)
	buttons.OnAccepted(func() {
		if !online {
			return
		}
		sub := freshrss.Subscription{Title: strings.TrimSpace(name.Text()), Folder: strings.TrimSpace(folder.CurrentText())}
		if i := feeds.CurrentIndex() - firstFeed; !subscribeOnly && i >= 0 && i < len(subs) {
			sub.ID = subs[i].ID
			if sub.Title == "" {
				message.SetText("Enter a feed title.")
				return
			}
			apply("edit", sub)
			return
		}
		raw := strings.TrimSpace(feedURL())
		if !reader.WebLink(raw) {
			message.SetText("Enter an HTTP or HTTPS feed URL without credentials.")
			url.SetFocus()
			return
		}
		sub.ID = "feed/" + raw
		apply("subscribe", sub)
	})
	url.SetText(initialURL)
	fitWindow(d.QWidget, 31*d.FontMetrics().Height(), d.SizeHint().Height())
	d.Open()
	if !online {
		feeds.SetFocus()
	} else if feeds.CurrentIndex() < firstFeed {
		url.SetFocus()
		url.SetCursorPosition(0)
	} else {
		name.SetFocus()
	}
	return d
}

func (s *shell) subscriptionReadiness(c *session) string {
	if c == nil || s.session != c || !c.canLoadRemote() {
		return "Reconnect to FreshRSS before changing feeds."
	}
	if c.editing || c.syncing != nil || c.download != nil || c.busy || s.bulk.saving || c.failure != nil {
		return "Finish syncing before changing feeds."
	}
	return ""
}

func (s *shell) subscriptionProblem(c *session, action string, sub freshrss.Subscription) string {
	if problem := s.subscriptionReadiness(c); problem != "" {
		return problem
	}
	_, subscribed := s.subscriptionForKey("feed:" + sub.ID)
	if action == "subscribe" && subscribed {
		return "You already subscribe to this feed."
	}
	if action != "subscribe" && !subscribed {
		return "This feed is no longer in your subscriptions."
	}
	if action == "unsubscribe" && s.pendingForFeed(sub.ID) {
		return "Sync or cancel pending changes for this feed first."
	}
	return ""
}

func (s *shell) unsubscribeFeed(key string) {
	sub, ok := s.subscriptionForKey(key)
	if !ok {
		return
	}
	c := s.session
	if problem := s.subscriptionProblem(c, "unsubscribe", sub); problem != "" {
		s.StatusBar().ShowMessage2(problem, 5000)
		return
	}
	confirmUnsubscribe(s.QWidget, sub, func() {
		if problem := s.subscriptionProblem(c, "unsubscribe", sub); problem != "" {
			s.StatusBar().ShowMessage2(problem, 5000)
			return
		}
		s.changeSubscription("unsubscribe", sub)
	})
}

func confirmUnsubscribe(parent *qt.QWidget, sub freshrss.Subscription, yes func()) {
	box := qt.NewQMessageBox6(qt.QMessageBox__Warning, "Unsubscribe from Feed", "Unsubscribe from "+sub.Title+"?", qt.QMessageBox__Cancel, parent)
	box.SetAttribute(qt.WA_DeleteOnClose)
	box.SetTextFormat(qt.PlainText)
	box.SetInformativeText("FreshRSS will remove this subscription. Cached articles may remain on this device.")
	box.SetDefaultButtonWithButton(qt.QMessageBox__Cancel)
	box.AddButton2("Unsubscribe", qt.QMessageBox__DestructiveRole).OnClicked(yes)
	box.Open()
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
