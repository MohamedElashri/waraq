package main

import (
	"fmt"
	"slices"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
)

func (s *shell) readerPane(open func(*qt.QUrl) bool) {
	layout := s.pane(222)
	s.imageCommands()
	s.view = newReader(nil, func(link *qt.QUrl) bool {
		if s.appearance.LinkAction == copyReaderLink {
			qt.QGuiApplication_Clipboard().SetText(link.ToString())
			s.StatusBar().ShowMessage2("Link copied", 1500)
			return true
		}
		return open(link)
	})
	s.view.OnAnchorClicked(s.enlargeImage)
	reflow := qt.NewQTimer2(s.QObject)
	reflow.SetSingleShot(true)
	reflow.OnTimeout(func() {
		if len(s.pictures.page.loaded) > 0 {
			s.redrawImages()
		}
	})
	s.view.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		centerArticle(s.view, s.appearance)
		wrapToViewport(s.view)
		if len(s.pictures.page.loaded) > 0 && e.Size().Width() != e.OldSize().Width() {
			reflow.Start(80)
		}
	})
	s.setupArticleMedia(layout, open)
	layout.AddWidget(s.view.QWidget)
	s.setupArticleFind(layout)
}

func (s *shell) icon(name string, fallback qt.QStyle__StandardPixmap) *qt.QIcon {
	return qt.QIcon_FromTheme2(name, s.Style().StandardIcon(fallback, nil, s.QWidget))
}

func tool(text, tip string, icon *qt.QIcon) *qt.QToolButton {
	b := qt.NewQToolButton2()
	b.SetAutoRaise(true)
	b.SetFocusPolicy(qt.TabFocus)
	b.SetText(text)
	b.SetToolTip(tip)
	b.SetToolButtonStyle(qt.ToolButtonTextBesideIcon)
	b.SetIcon(icon)
	unit := b.FontMetrics().Height()
	size := qt.NewQSize2(unit, unit)
	defer size.Delete()
	b.SetIconSize(size)
	b.SetMinimumHeight(2 * unit)
	return b
}

func (s *shell) actionTool(text, tip string, icon *qt.QIcon, fn func()) *qt.QToolButton {
	b := tool(text, tip, icon)
	a := qt.NewQAction6(icon, text, s.QObject)
	a.SetToolTip(tip)
	a.OnTriggered(fn)
	b.SetDefaultAction(a)
	return b
}

func (s *shell) toolbar(open func(*qt.QUrl) bool) {
	bar := qt.NewQToolBar4("Reading", s.QWidget)
	s.AddToolBarWithToolbar(bar)
	bar.SetMovable(false)
	small := s.Style().PixelMetric(qt.QStyle__PM_SmallIconSize, nil, s.QWidget)
	iconSize := qt.NewQSize2(small, small)
	defer iconSize.Delete()
	bar.SetIconSize(iconSize)
	bar.SetFloatable(false)
	s.subscribe = s.actionTool("Subscribe to Feed...", "Add or manage feeds", s.symbol("list-add"), func() {
		s.manageFeeds("", true)
	})
	s.subscribe.DefaultAction().SetEnabled(false)
	s.subscribe.SetAccessibleName("Add or manage feeds")
	back := s.actionTool("Back", "Back in reading history (Alt+Left)", s.icon("go-previous", qt.QStyle__SP_ArrowBack), func() { s.revisit(-1) })
	forward := s.actionTool("Forward", "Forward in reading history (Alt+Right)", s.icon("go-next", qt.QStyle__SP_ArrowForward), func() { s.revisit(1) })
	back.SetArrowType(qt.LeftArrow)
	forward.SetArrowType(qt.RightArrow)
	s.back, s.forward = back.DefaultAction(), forward.DefaultAction()
	s.previous = s.actionTool("Previous Article", "Previous article (K)", s.icon("go-up", qt.QStyle__SP_ArrowUp), func() { s.step(-1) })
	s.next = s.actionTool("Next Article", "Next article (J)", s.icon("go-down", qt.QStyle__SP_ArrowDown), func() { s.step(1) })
	// Let the active style draw navigation arrows against the toolbar palette.
	s.previous.DefaultAction().SetIconText("Previous")
	s.next.DefaultAction().SetIconText("Next")
	s.previous.SetArrowType(qt.UpArrow)
	s.next.SetArrowType(qt.DownArrow)
	s.nextUnread = s.actionTool("Next Unread", "Next unread article in this view (N)", s.symbol("go-next-skip"), func() { s.selectRow(s.unreadRow()) })
	s.nextUnread.DefaultAction().SetAutoRepeat(false)
	s.read = s.actionTool("Mark Read", "Mark Read (M)", s.symbol("mail-unread"), func() { s.setSelected(freshrss.Read, !s.bulk.allRead) })
	s.star = s.actionTool("Star", "Star (S)", s.symbol("non-starred"), func() { s.setSelected(freshrss.Starred, !s.bulk.allStarred) })
	s.star.DefaultAction().SetCheckable(true)
	readerButton := s.actionTool("Reader View", readerTip, s.symbol("view-readermode"), s.toggleReader)
	s.setupReader(readerButton.DefaultAction())
	s.original = s.actionTool("Open Original", "Open in your browser (O)", s.symbol("internet-web-browser"), func() {
		link := qt.NewQUrl3(s.current.original)
		defer link.Delete()
		if link.IsValid() {
			open(link)
		}
	})
	// Some styles give text-only tools a smaller size hint than their padded label.
	labelWidth := s.original.FontMetrics().HorizontalAdvance(s.original.Text())
	s.original.SetMinimumWidth(max(s.original.SizeHint().Width(), labelWidth+16))
	s.smaller = s.actionTool("A-", "Smaller text (Ctrl+-)", qt.QIcon_FromTheme("zoom-out"), func() { s.zoom(-1) })
	s.resetSize = qt.NewQAction5("Reset Text Size", s.QObject)
	s.resetSize.SetIconText(fmt.Sprintf("%d pt", s.appearance.FontSize))
	s.resetSize.SetToolTip("Reset text size (Ctrl+0)")
	s.resetSize.OnTriggered(func() {
		if s.appearance.FontSize != 13 {
			s.zoom(13 - s.appearance.FontSize)
		}
	})
	level := qt.NewQToolButton2()
	level.SetAutoRaise(true)
	level.SetFocusPolicy(qt.TabFocus)
	level.SetToolButtonStyle(qt.ToolButtonTextOnly)
	level.SetAccessibleName("Reset text size")
	level.SetDefaultAction(s.resetSize)
	s.larger = s.actionTool("A+", "Larger text (Ctrl++)", qt.QIcon_FromTheme("zoom-in"), func() { s.zoom(1) })
	s.smaller.SetAccessibleName("Smaller text")
	s.larger.SetAccessibleName("Larger text")
	mode := tool("Reading mode", "Toggle reading mode (F11)", s.symbol("view-fullscreen"))
	s.menu = qt.NewQMenu(s.QWidget)
	menu := tool("Menu", "Application menu (F10)", s.symbol("application-menu"))
	if !menu.Icon().IsNull() {
		menu.SetToolButtonStyle(qt.ToolButtonIconOnly)
	}
	menu.SetAccessibleName("Application menu")
	s.shortcuts(menu, mode, open)
	s.setupToolbar(bar, menu, []toolbarItem{
		{"subscribe", "Subscribe to Feed", "connection", s.subscribe},
		{"sync", "Sync Now", "connection", s.syncButton},
		{"refresh", "Reconnect or Retry", "connection", s.refresh},
		{"back", "Back", "history", back},
		{"forward", "Forward", "history", forward},
		{"previous", "Previous Article", "navigation", s.previous},
		{"next", "Next Article", "navigation", s.next},
		{"unread", "Next Unread", "navigation", s.nextUnread},
		{"read", "Mark Read or Unread", "article", s.read},
		{"star", "Star or Unstar", "article", s.star},
		{"reader", "Reader View", "article", readerButton},
		{"original", "Open Original", "article", s.original},
		{"mode", "Reading Mode", "mode", mode},
		{"smaller", "Smaller Text", "size", s.smaller},
		{"size", "Reset Text Size", "size", level},
		{"larger", "Larger Text", "size", s.larger},
	})
}

func (s *shell) adjacent(delta int) int {
	if s.current == nil {
		return -1
	}
	row := slices.IndexFunc(s.items, func(a article) bool { return s.current.id == a.id })
	for i := row + delta; i >= 0 && i < len(s.items); i += delta {
		if !s.list.Item(i).IsHidden() {
			return i
		}
	}
	return -1
}

func (s *shell) step(delta int) {
	s.selectRow(s.adjacent(delta))
}

// Walk from the open article, wrapping once within the filtered timeline.
func (s *shell) unreadRow() int {
	if s.current == nil {
		return -1
	}
	start := slices.IndexFunc(s.items, func(a article) bool { return a.id == s.current.id })
	for offset := 1; offset < len(s.items); offset++ {
		row := (start + offset) % len(s.items)
		if !s.items[row].read && !s.list.Item(row).IsHidden() {
			return row
		}
	}
	return -1
}

func (s *shell) pageOrAdvance() {
	if s.current == nil {
		return
	}
	if s.compactPage == compactTimeline {
		s.openPreview()
		return
	}
	bar := s.view.VerticalScrollBar()
	if bar.Value() < bar.Maximum() {
		bar.SetValue(bar.Value() + max(1, bar.PageStep()-s.view.FontMetrics().Height()))
		return
	}
	if action := s.nextUnread.DefaultAction(); action.IsEnabled() {
		action.Trigger()
	} else {
		// Showing the status bar here changes the viewport height and
		// makes the last line disappear below the new scroll maximum.
		view := s.view.Viewport()
		at := qt.NewQPoint2(view.Width()/3, max(0, view.Height()-3*view.FontMetrics().Height()))
		defer at.Delete()
		qt.QToolTip_ShowText4(view.MapToGlobalWithQPoint(at), "No other unread articles in this view", view, view.Rect(), 1800)
	}
}

func (s *shell) listKeys() {
	s.tree.OnKeyPressEvent(func(super func(*qt.QKeyEvent), e *qt.QKeyEvent) {
		item := s.tree.CurrentItem()
		if s.compactPage == compactLibrary && e.Modifiers() == qt.NoModifier && item != nil &&
			item.Flags()&qt.ItemIsSelectable != 0 && (qt.Key(e.Key()) == qt.Key_Return || qt.Key(e.Key()) == qt.Key_Enter) {
			s.showCompactPage(compactTimeline)
			return
		}
		// Let Left collapse an expanded folder and Right expand a closed one
		// before moving across to the timeline.
		if e.Modifiers() == qt.NoModifier && s.paneKey(e) == qt.Key_Right && item != nil &&
			(item.ChildCount() == 0 || item.IsExpanded() == (s.workspace.Layout != mirrored)) {
			s.showCompactPage(compactTimeline)
			s.focusTimeline()
			return
		}
		super(e)
	})
	s.view.OnKeyPressEvent(func(super func(*qt.QKeyEvent), e *qt.QKeyEvent) {
		if e.Modifiers() == qt.NoModifier && s.paneKey(e) == qt.Key_Left && (s.list.IsVisible() || s.compactPage == compactReader) && s.view.HorizontalScrollBar().Maximum() == 0 {
			s.showCompactPage(compactTimeline)
			s.focusTimeline()
			return
		}
		super(e)
	})
	s.search.OnTextEdited(func(string) {
		if s.focusAction.IsChecked() {
			s.focusAction.SetChecked(false)
			s.search.SetFocus()
		}
	})
	s.list.OnKeyPressEvent(func(super func(*qt.QKeyEvent), e *qt.QKeyEvent) {
		// Native extended selection must not open or mark the focused row.
		if e.Modifiers()&(qt.ShiftModifier|qt.ControlModifier) != 0 {
			super(e)
			return
		}
		if binding := s.articleShortcut(e); binding != "" {
			// A direct key event can bypass paging. Disabled shortcuts must
			// also stay out of Qt's title search.
			if binding == "page-or-advance" && !e.IsAutoRepeat() {
				s.pageOrAdvance()
			}
			return
		}
		switch s.paneKey(e) {
		case qt.Key_Left:
			if e.Modifiers() == qt.NoModifier && (s.tree.IsVisible() || s.compactPage == compactTimeline) {
				s.showCompactPage(compactLibrary)
				s.tree.SetFocus()
			} else {
				super(e)
			}
		case qt.Key_Right:
			if e.Modifiers() == qt.NoModifier && s.current != nil {
				s.showCompactPage(compactReader)
				s.view.SetFocus()
			} else {
				super(e)
			}
		case qt.Key_Space:
			// Keep QListWidget from moving its current index to a hidden row.
			return
		case qt.Key_Return, qt.Key_Enter:
			if len(s.bulk.selected) > 1 {
				s.selectRow(s.list.CurrentRow())
				s.showCompactPage(compactReader)
			} else {
				s.openPreview()
			}
		default:
			// Qt navigates from the focused row, which can differ from the
			// preview. Only fall back to the reader when a filter has hidden its row.
			before := s.list.CurrentRow()
			if before < 0 {
				switch qt.Key(e.Key()) {
				case qt.Key_Down:
					s.step(1)
					return
				case qt.Key_Up:
					s.step(-1)
					return
				}
			}
			super(e)
			if row := s.list.CurrentRow(); row != before {
				s.selectRow(row)
			}
		}
	})
}
