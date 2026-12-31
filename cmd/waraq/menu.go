package main

import qt "github.com/mappu/miqt/qt6"

func shortcut(action *qt.QAction, keys string) {
	seq := qt.NewQKeySequence2(keys)
	defer seq.Delete()
	action.SetShortcut(seq)
	action.SetShortcutVisibleInContextMenu(true)
}

// On Wayland a popup can retain the opening shortcut's modifier until
// the grab ends. Qt's normal Cancel binding only matches plain Escape.
func allowModifiedEscape(menu *qt.QMenu, modifier qt.KeyboardModifier) {
	filter := qt.NewQObject2(menu.QObject)
	filter.OnEventFilter(func(_ func(*qt.QObject, *qt.QEvent) bool, _ *qt.QObject, event *qt.QEvent) bool {
		if event.Type() == qt.QEvent__KeyPress {
			key := qt.UnsafeNewQKeyEvent(event.UnsafePointer())
			if key.Key() == int(qt.Key_Escape) && key.Modifiers() == modifier {
				menu.Close()
				return true
			}
		}
		return false
	})
	menu.InstallEventFilter(filter)
}

func (s *shell) shortcuts(menu, mode *qt.QToolButton, open func(*qt.QUrl) bool) {
	bind := func(keys string, action func()) *qt.QAction {
		cmd := qt.NewQAction4(s.QObject)
		shortcut(cmd, keys)
		if action != nil {
			cmd.OnTriggered(action)
		}
		s.AddAction(cmd)
		return cmd
	}
	entry := func(name, keys string, fn func()) *qt.QAction {
		cmd := bind(keys, fn)
		cmd.SetText(name)
		s.menu.AddAction(cmd)
		return cmd
	}
	// Anchor the popup to the toolbar's trailing edge for both mouse and keyboard.
	showMenu := func() {
		x := 0
		if !menu.IsRightToLeft() {
			x = menu.Width() - s.menu.SizeHint().Width()
		}
		pos := qt.NewQPoint2(x, menu.Height())
		defer pos.Delete()
		menu.SetDown(true)
		s.menu.SetNoReplayFor(menu.QWidget)
		s.menu.Popup(menu.MapToGlobalWithQPoint(pos))
	}
	menu.OnPressed(showMenu)
	s.menu.OnAboutToHide(func() { menu.SetDown(false) })
	bind("F10", showMenu)
	entry("Find Articles", "Ctrl+F", func() {
		s.focusAction.SetChecked(false)
		s.search.SetFocus()
		s.search.SelectAll()
	}).SetIcon(qt.QIcon_FromTheme2("edit-find", qt.QIcon_FromTheme("system-search")))
	s.menu.AddMenu(s.searchOptions)
	s.navigationCommands(bind)
	s.findOpen = entry("Find in Article", "Ctrl+Shift+F", s.openArticleFind)
	s.findOpen.SetIcon(qt.QIcon_FromTheme("edit-find"))
	s.findForward = bind("F3", func() { s.findNext(false) })
	s.findBackward = bind("Shift+F3", func() { s.findNext(true) })
	s.articleMenu = s.menu.AddMenuWithTitle("Article")
	shortcut(s.back, "Alt+Left")
	shortcut(s.forward, "Alt+Right")
	for _, action := range []*qt.QAction{s.back, s.forward} {
		s.AddAction(action)
		s.menu.AddAction(action)
	}
	s.copyLink = bind("Ctrl+Shift+C", func() {
		qt.QGuiApplication_Clipboard().SetText(s.current.original)
		s.StatusBar().ShowMessage2("Article link copied", 1500)
	})
	s.copyLink.SetText("Copy Article Link")
	s.copyLink.SetIcon(qt.QIcon_FromTheme("edit-copy"))
	s.setupShare(open)
	s.articleCommands()
	s.selectionCommands()
	allowModifiedEscape(s.articleMenu, qt.ShiftModifier)
	allowModifiedEscape(s.bulk.menu, qt.ShiftModifier)
	s.menu.AddSeparator()
	s.showLibraryAction = entry("Show Library", "F9", nil)
	s.showLibraryAction.SetIcon(s.symbol("sidebar-show"))
	s.showLibraryAction.SetIconText("Library")
	s.showLibraryAction.SetToolTip("Show or hide the library (F9)")
	s.showLibraryAction.SetCheckable(true)
	s.showLibraryAction.SetChecked(true)
	focusTimeline := func() {
		if s.list.IsVisible() {
			s.list.SetFocus()
		} else if s.current != nil {
			s.view.SetFocus()
		} else {
			s.search.SetFocus()
		}
	}
	s.showLibraryAction.OnToggled(func(show bool) {
		s.focusAction.SetChecked(false)
		leavingTree := !show && s.tree.HasFocus()
		s.showPanes(show, true)
		if leavingTree {
			focusTimeline()
		}
	})
	s.hideReadFeeds = qt.NewQAction5("Hide Read Feeds", s.QObject)
	s.hideReadFeeds.SetCheckable(true)
	s.hideReadFeeds.OnToggled(func(bool) { s.filterFeeds() })
	s.menu.AddAction(s.hideReadFeeds)
	smart := qt.NewQAction5("Configure Smart Feeds...", s.QObject)
	smart.OnTriggered(func() { s.configureSmartFeeds() })
	s.menu.AddAction(smart)
	s.menu.AddMenu(s.timelineMenu)
	s.layoutCommands()
	s.focusAction = entry("Reading Mode", "F11", nil)
	s.focusAction.SetCheckable(true)
	s.focusAction.SetIcon(mode.Icon())
	s.focusAction.SetToolTip(mode.ToolTip())
	mode.SetDefaultAction(s.focusAction)
	s.focusAction.OnToggled(func(on bool) {
		s.showPanes(!on && s.showLibraryAction.IsChecked(), !on)
		if on {
			s.clearGroup()
			s.view.SetFocus()
		} else {
			focusTimeline()
		}
	})
	entry("Reader Appearance...", "Ctrl+,", s.showAppearance).SetIcon(qt.QIcon_FromTheme("preferences-desktop-font"))
	s.menu.AddAction(s.pictures.clear)
	sizeMenu := s.menu.AddMenuWithTitle("Text Size")
	zoom := func(b *qt.QToolButton, label, keys string) {
		a := b.DefaultAction()
		a.SetIconText(b.Text())
		a.SetText(label)
		shortcut(a, keys)
		s.AddAction(a)
		sizeMenu.AddAction(a)
	}
	zoom(s.larger, "Larger Text", "Ctrl++")
	zoom(s.smaller, "Smaller Text", "Ctrl+-")
	shortcut(s.resetSize, "Ctrl+0")
	s.AddAction(s.resetSize)
	sizeMenu.AddAction(s.resetSize)
	s.menu.AddSeparator()
	shortcut(s.refresh.DefaultAction(), "Ctrl+R")
	shortcut(s.syncButton.DefaultAction(), "F5")
	s.accountMenu()
	s.menu.AddSeparator()
	entry("Keyboard Shortcuts", "F1", s.shortcutHelp).SetIcon(qt.QIcon_FromTheme("input-keyboard"))
	s.setupUpdates(open)
	entry("Quit", "Ctrl+Q", func() { s.Close() }).SetIcon(qt.QIcon_FromTheme("application-exit"))
	bind("Escape", func() {
		if s.find.bar.IsVisible() {
			s.closeArticleFind()
			return
		}
		if s.focusAction.IsChecked() {
			s.focusAction.SetChecked(false)
			return
		}
		if len(s.bulk.selected) > 0 {
			s.clearGroup()
			s.list.SetFocus()
			return
		}
		s.clearQuery()
		s.list.SetFocus()
	})
	bind("Ctrl+=", s.larger.DefaultAction().Trigger)

	s.listKeys()
}

// A single action carries its label, shortcut and enabled state across
// the toolbar, the Article submenu and the list's context menu.
func (s *shell) articleCommands() {
	add := func(button *qt.QToolButton, key string) {
		action := button.DefaultAction()
		shortcut(action, key)
		action.SetShortcutContext(qt.WidgetShortcut)
		s.list.AddAction(action)
		s.view.AddAction(action)
		s.articleMenu.AddAction(action)
	}
	s.articleMenu.AddAction(s.preview.DefaultAction())
	add(s.read, "M")
	add(s.star, "S")
	s.readLater = qt.NewQAction5("Read Later", s.QObject)
	s.readLater.SetCheckable(true)
	s.readLater.SetToolTip("Keep this article on this device")
	s.readLater.OnTriggered(s.toggleLater)
	s.articleMenu.AddAction(s.readLater)
	s.goFeed = qt.NewQAction5("Go to Feed", s.QObject)
	s.goFeed.OnTriggered(func() {
		if key := s.sourceKey(); key != "" {
			s.goToScope(key)
		}
	})
	s.articleMenu.AddAction(s.goFeed)
	s.articleMenu.AddSeparator()
	add(s.original, "O")
	s.articleMenu.AddAction(s.copyLink)
	s.articleMenu.AddMenu(s.share)
	s.articleMenu.AddAction(s.findOpen)
	s.articleMenu.AddSeparator()
	s.articleMenu.AddAction(s.full.toggle)
	s.articleMenu.AddAction(s.full.prepare)
	s.articleMenu.AddAction(s.full.prefer)
	s.articleMenu.AddSeparator()
	s.articleMenu.AddAction(s.pictures.load)
	s.articleMenu.AddAction(s.pictures.trust)
	// Keep the text browser's native selection and hyperlink commands.
	readerActions := s.articleMenu.Actions()
	readerMenu := func(pos *qt.QPoint) {
		s.clearGroup()
		menu := s.view.CreateStandardContextMenuWithPosition(pos)
		menu.SetAttribute(qt.WA_DeleteOnClose)
		allowModifiedEscape(menu, qt.ShiftModifier)
		menu.AddSeparator()
		menu.AddActions(readerActions)
		menu.Popup(s.view.Viewport().MapToGlobalWithQPoint(pos))
	}
	s.view.OnContextMenuEvent(func(_ func(*qt.QContextMenuEvent), e *qt.QContextMenuEvent) {
		readerMenu(e.Pos())
	})
	s.articleMenu.AddSeparator()
	add(s.previous, "K")
	add(s.next, "J")
	add(s.nextUnread, "N")
	page := qt.NewQAction5("Scroll or Next Unread", s.QObject)
	shortcut(page, "Space")
	page.SetShortcutContext(qt.WidgetShortcut)
	page.SetAutoRepeat(false)
	page.OnTriggered(s.pageOrAdvance)
	s.list.AddAction(page)
	s.view.AddAction(page)
	s.articleMenu.AddAction(page)

	popup := func(row int, pos *qt.QPoint) {
		if len(s.bulk.selected) > 1 && s.list.Item(row).IsSelected() {
			s.bulk.menu.Popup(pos)
			return
		}
		if !s.previewRow(row) {
			return
		}
		// A context preview changes the reader without opening the new
		// article, so refilter the previously held read row here.
		s.bulk.selected = nil
		s.update(true)
		s.articleMenu.Popup(pos)
	}
	keyboard := func() {
		if s.view.HasFocus() {
			pos := s.view.CursorRect2().BottomLeft()
			if rect := s.view.Viewport().Rect(); !rect.ContainsWithQPoint(pos) {
				pos = rect.Center()
			}
			readerMenu(pos)
			return
		}
		item := s.list.CurrentItem()
		if len(s.bulk.selected) > 1 && (item == nil || !item.IsSelected()) {
			if rows := s.list.SelectedItems(); len(rows) > 0 {
				item = rows[0]
			}
		}
		if item == nil || item.IsHidden() {
			return
		}
		s.list.ScrollToItem(item)
		pos := s.list.VisualItemRect(item).Center()
		popup(s.list.Row(item), s.list.Viewport().MapToGlobalWithQPoint(pos))
	}
	// A secondary click previews the row without emitting itemClicked,
	// which would otherwise mark the article as read.
	// Remember modifiers at press time, even if released before the button.
	modified := false
	s.list.OnMousePressEvent(func(super func(*qt.QMouseEvent), e *qt.QMouseEvent) {
		if e.Button() != qt.RightButton {
			modified = e.Modifiers()&(qt.ControlModifier|qt.ShiftModifier) != 0
			super(e)
		}
	})
	s.list.OnItemClicked(func(item *qt.QListWidgetItem) {
		if !modified && len(s.bulk.selected) == 0 {
			s.selectRow(s.list.Row(item))
		}
	})
	s.list.OnContextMenuEvent(func(_ func(*qt.QContextMenuEvent), e *qt.QContextMenuEvent) {
		if e.Reason() == qt.QContextMenuEvent__Keyboard {
			keyboard()
			return
		}
		if item := s.list.ItemAt(e.Pos()); item != nil {
			popup(s.list.Row(item), e.GlobalPos())
		}
	})
	context := qt.NewQAction4(s.list.QObject)
	shortcut(context, "Shift+F10")
	context.SetShortcutContext(qt.WidgetShortcut)
	context.OnTriggered(keyboard)
	s.list.AddAction(context)
	s.view.AddAction(context)
}
