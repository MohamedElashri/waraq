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
	entry := func(parent *qt.QMenu, name, keys string, fn func()) *qt.QAction {
		cmd := bind(keys, fn)
		cmd.SetText(name)
		parent.AddAction(cmd)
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
	findArticles := entry(s.menu, "Find Articles", "Ctrl+F", func() {
		s.focusAction.SetChecked(false)
		s.showCompactPage(compactTimeline)
		s.search.SetFocus()
		s.search.SelectAll()
	})
	findArticles.SetIcon(qt.QIcon_FromTheme2("edit-find", qt.QIcon_FromTheme("system-search")))
	s.addShortcutBinding("find-articles", "Find articles", findArticles)
	s.findOpen = entry(s.menu, "Find in Article", "Ctrl+Shift+F", s.openArticleFind)
	s.findOpen.SetIcon(qt.QIcon_FromTheme("edit-find"))
	s.addShortcutBinding("find-in-article", "Find in article", s.findOpen)
	s.findForward = bind("F3", func() { s.findNext(false) })
	s.findBackward = bind("Shift+F3", func() { s.findNext(true) })
	s.addShortcutBinding("next-match", "Next match", s.findForward)
	s.addShortcutBinding("previous-match", "Previous match", s.findBackward)
	s.menu.AddMenu(s.searchOptions)
	navigate := s.navigationCommands(bind)
	shortcut(s.back, "Alt+Left")
	shortcut(s.forward, "Alt+Right")
	s.addShortcutBinding("back", "Back in history", s.back)
	s.addShortcutBinding("forward", "Forward in history", s.forward)
	navigate.AddSeparator()
	for _, action := range []*qt.QAction{s.back, s.forward} {
		s.AddAction(action)
		navigate.AddAction(action)
	}
	s.menu.AddSeparator()
	s.articleMenu = s.menu.AddMenuWithTitle("Article")
	s.copyLink = bind("Ctrl+Shift+C", func() {
		qt.QGuiApplication_Clipboard().SetText(s.current.original)
		s.StatusBar().ShowMessage2("Article link copied", 1500)
	})
	s.copyLink.SetText("Copy Article Link")
	s.copyLink.SetIcon(qt.QIcon_FromTheme("edit-copy"))
	s.addShortcutBinding("copy-link", "Copy article link", s.copyLink)
	s.setupShare(open)
	s.articleCommands()
	s.selectionCommands()
	s.addArticleLabelMenu(s.bulk.menu, true)
	allowModifiedEscape(s.articleMenu, qt.ShiftModifier)
	allowModifiedEscape(s.bulk.menu, qt.ShiftModifier)
	view := s.menu.AddMenuWithTitle("View")
	s.showLibraryAction = entry(view, "Show Library", "F9", nil)
	s.showLibraryAction.SetIcon(s.symbol("sidebar-show"))
	s.showLibraryAction.SetIconText("Library")
	s.showLibraryAction.SetToolTip("Show or hide the library (F9)")
	s.addShortcutBinding("show-library", "Show or hide the library", s.showLibraryAction)
	s.showLibraryAction.SetCheckable(true)
	s.showLibraryAction.SetChecked(true)
	s.showLibraryAction.OnToggled(func(show bool) {
		s.focusAction.SetChecked(false)
		if s.compactPage != compactOff {
			if show {
				s.showCompactPage(compactLibrary)
			} else {
				s.showCompactPage(compactTimeline)
			}
			return
		}
		leavingTree := !show && s.tree.HasFocus()
		s.showPanes(show, true)
		if leavingTree {
			s.focusTimeline()
		}
	})
	s.hideReadFeeds = qt.NewQAction5("Hide Read Feeds", s.QObject)
	s.hideReadFeeds.SetCheckable(true)
	s.hideReadFeeds.OnToggled(func(enabled bool) {
		s.workspace.HideReadFeeds = enabled
		s.filterFeeds()
	})
	s.layoutCommands()
	s.focusAction = entry(view, "Reading Mode", "F11", nil)
	s.focusAction.SetCheckable(true)
	s.focusAction.SetIcon(mode.Icon())
	s.focusAction.SetToolTip(mode.ToolTip())
	s.addShortcutBinding("reading-mode", "Toggle reading mode", s.focusAction)
	mode.SetDefaultAction(s.focusAction)
	s.focusAction.OnToggled(func(on bool) {
		if on {
			s.showCompactPage(compactReader)
		} else {
			s.showCompactPage(compactTimeline)
		}
		s.showPanes(!on && s.showLibraryAction.IsChecked(), !on)
		if on {
			s.clearGroup()
			s.view.SetFocus()
		} else {
			s.focusTimeline()
		}
	})
	view.AddSeparator()
	zoom := func(b *qt.QToolButton, label, keys string) {
		a := b.DefaultAction()
		a.SetIconText(b.Text())
		a.SetText(label)
		shortcut(a, keys)
		s.AddAction(a)
		view.AddAction(a)
	}
	zoom(s.larger, "Larger Text", "Ctrl++")
	zoom(s.smaller, "Smaller Text", "Ctrl+-")
	s.addShortcutBinding("larger-text", "Larger text", s.larger.DefaultAction(), "Ctrl+=")
	s.addShortcutBinding("smaller-text", "Smaller text", s.smaller.DefaultAction())
	shortcut(s.resetSize, "Ctrl+0")
	s.addShortcutBinding("reset-text-size", "Reset article text size", s.resetSize)
	s.AddAction(s.resetSize)
	view.AddAction(s.resetSize)
	s.menu.AddSeparator()
	shortcut(s.refresh.DefaultAction(), "Ctrl+R")
	shortcut(s.syncButton.DefaultAction(), "F5")
	s.addShortcutBinding("reconnect", "Reconnect or retry", s.refresh.DefaultAction())
	s.addShortcutBinding("sync", "Sync now", s.syncButton.DefaultAction())
	s.accountMenu()
	entry(s.menu, "Settings...", "Ctrl+,", s.showSettings).SetIcon(qt.QIcon_FromTheme("preferences-system"))
	entry(s.menu, "Keyboard Shortcuts", "F1", s.shortcutHelp).SetIcon(qt.QIcon_FromTheme("input-keyboard"))
	s.menu.AddSeparator()
	s.setupUpdates(open)
	entry(s.menu, "Quit", "Ctrl+Q", func() { s.Close() }).SetIcon(qt.QIcon_FromTheme("application-exit"))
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
		if s.compactPage == compactReader || s.compactPage == compactLibrary {
			s.showCompactPage(compactTimeline)
			return
		}
		s.clearQuery()
		s.focusTimeline()
	})
	s.listKeys()
}

// A single action carries its label, shortcut and enabled state across
// the toolbar, the Article submenu and the list's context menu.
func (s *shell) articleCommands() {
	add := func(id, label string, button *qt.QToolButton, key string) {
		action := button.DefaultAction()
		shortcut(action, key)
		action.SetShortcutContext(qt.WidgetShortcut)
		s.addShortcutBinding(id, label, action)
		s.list.AddAction(action)
		s.view.AddAction(action)
		s.articleMenu.AddAction(action)
	}
	s.articleMenu.AddAction(s.preview.DefaultAction())
	add("toggle-read", "Mark read or unread", s.read, "M")
	add("toggle-star", "Star or unstar", s.star, "S")
	s.readLater = qt.NewQAction5("Read Later", s.QObject)
	s.readLater.SetCheckable(true)
	s.readLater.SetToolTip("Keep this article on this device")
	s.readLater.OnTriggered(s.toggleLater)
	s.articleMenu.AddAction(s.readLater)
	s.addArticleLabelMenu(s.articleMenu, false)
	s.goFeed = qt.NewQAction5("Go to Feed", s.QObject)
	s.goFeed.OnTriggered(func() {
		if key := s.sourceKey(); key != "" {
			s.goToScope(key)
		}
	})
	s.articleMenu.AddAction(s.goFeed)
	s.articleMenu.AddSeparator()
	add("open-original", "Open original in browser", s.original, "O")
	s.articleMenu.AddAction(s.copyLink)
	s.saveArticle = s.articleExportCommand()
	s.articleMenu.AddAction(s.saveArticle)
	s.saveArticlePDF = s.articlePDFCommand()
	s.articleMenu.AddAction(s.saveArticlePDF)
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
	add("previous-article", "Previous article", s.previous, "K")
	add("next-article", "Next article", s.next, "J")
	add("next-unread", "Next unread article", s.nextUnread, "N")
	page := qt.NewQAction5("Scroll or Next Unread", s.QObject)
	shortcut(page, "Space")
	page.SetShortcutContext(qt.WidgetShortcut)
	page.SetAutoRepeat(false)
	page.OnTriggered(s.pageOrAdvance)
	s.addShortcutBinding("page-or-advance", "Scroll or go to next unread", page)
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
	modified, headingPress := false, false
	s.list.OnMousePressEvent(func(super func(*qt.QMouseEvent), e *qt.QMouseEvent) {
		headingPress = s.timelineHeadingAt(e.Pos())
		if e.Button() != qt.RightButton && !headingPress {
			modified = e.Modifiers()&(qt.ControlModifier|qt.ShiftModifier) != 0
			super(e)
		}
	})
	s.list.OnMouseReleaseEvent(func(super func(*qt.QMouseEvent), e *qt.QMouseEvent) {
		if !headingPress {
			super(e)
		}
		headingPress = false
	})
	s.list.OnItemClicked(func(item *qt.QListWidgetItem) {
		if !modified && len(s.bulk.selected) == 0 {
			s.selectRow(s.list.Row(item))
			s.showCompactPage(compactReader)
		}
	})
	s.list.OnContextMenuEvent(func(_ func(*qt.QContextMenuEvent), e *qt.QContextMenuEvent) {
		if e.Reason() == qt.QContextMenuEvent__Keyboard {
			keyboard()
			return
		}
		if s.timelineHeadingAt(e.Pos()) {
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
