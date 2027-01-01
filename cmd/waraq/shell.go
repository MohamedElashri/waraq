package main

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/reader"
	"waraq/internal/store"
)

const filterType = int(qt.QTreeWidgetItem__UserType)

type shell struct {
	*qt.QMainWindow
	splitter, stack                *qt.QSplitter
	readerWidget                   *qt.QWidget
	compactPage                    compactPage
	workspace                      store.Workspace
	settings                       *qt.QDialog
	layouts                        map[string]*qt.QAction
	layoutMenu                     *qt.QMenu
	resetPanes                     *qt.QAction
	tools                          toolbarControls
	db                             *store.DB
	day                            time.Time
	openLink                       func(*qt.QUrl) bool
	requestedSubscription          string
	signIn                         *signIn
	account                        *qt.QToolButton
	status                         *qt.QLabel
	accountSummary                 *qt.QAction
	pendingButton                  *qt.QToolButton
	autoConnect                    *qt.QAction
	readOnLeave, notify            *qt.QAction
	syncMinutes, notificationMin   int
	shortcutBindings               []shortcutBinding
	readingID                      string // Unread article explicitly opened in this session.
	retryConnect                   *qt.QTimer
	stopConnect                    context.CancelFunc
	attention                      bool
	session                        *session
	transport                      http.RoundTripper
	tree                           *qt.QTreeWidget
	feedDropTarget                 string
	labels                         articleLabelsState
	subscribe                      *qt.QToolButton
	libraryHeader                  *qt.QWidget
	search                         *qt.QLineEdit
	searchOptions                  *qt.QMenu
	searchIcon                     *qt.QAction
	recentSearches                 []string
	saved                          []store.SavedSearch
	advanced                       store.SearchFilter
	index                          searchIndex
	recentActions                  [10]*qt.QAction
	share                          *qt.QMenu
	list                           *qt.QListWidget
	heading, empty                 *qt.QLabel
	emptyPane                      *qt.QWidget
	emptyAction                    *qt.QPushButton
	emptyCommand                   func()
	timelineSectionRows            []int
	view                           *qt.QTextBrowser
	read, star, original           *qt.QToolButton
	smaller, larger                *qt.QToolButton
	refresh, syncButton            *qt.QToolButton
	libraryPane, listPane          *qt.QWidget
	previous, next                 *qt.QToolButton
	nextUnread                     *qt.QToolButton
	preview                        *qt.QToolButton
	unreadOnly                     *qt.QToolButton
	hideReadFeeds                  *qt.QAction
	total                          *qt.QLabel
	resetSize, copyLink            *qt.QAction
	saveArticle                    *qt.QAction
	saveArticlePDF                 *qt.QAction
	menu, articleMenu              *qt.QMenu
	showLibraryAction, focusAction *qt.QAction
	syncTimer, uploadTimer         *qt.QTimer
	wake                           wakeRefresh
	updates                        updateControls
	items                          []article
	filters                        []filter
	symbols                        map[string]*qt.QIcon
	feedIcons                      map[string]*qt.QIcon
	loadedFeedIcons                map[string]bool
	stopIcons                      context.CancelFunc
	historyLimit                   store.HistoryLimit
	timeline                       store.Timeline
	timelineMenu                   *qt.QMenu
	active                         int
	current                        *article
	appearance                     store.Appearance
	pictures                       imageControls
	media                          mediaControls
	full                           readerControls
	find                           articleFind
	findOpen                       *qt.QAction
	findForward, findBackward      *qt.QAction
	back, forward                  *qt.QAction
	history                        readingHistory
	bulk                           bulkControls
	positions                      map[string]store.Positions
	later                          map[string]bool
	readLater                      *qt.QAction
	goFeed                         *qt.QAction
}

type article struct {
	id, name, feedID, feed, folder string
	html, text, original, author   string
	enclosures                     string
	websiteURL                     string
	readerHTML, readerText         string
	positions                      store.Positions
	published                      time.Time
	read, starred                  bool
}

type filter struct {
	key   string
	node  *qt.QTreeWidgetItem
	match func(*article) bool
}

func (f filter) isSubscription() bool {
	return strings.HasPrefix(f.key, "folder:") || strings.HasPrefix(f.key, "feed:")
}

func newShell(items []article, open func(*qt.QUrl) bool) *shell {
	s := &shell{QMainWindow: qt.NewQMainWindow2(), splitter: qt.NewQSplitter2(), day: time.Now(), openLink: open, items: items, appearance: defaultAppearance(), timeline: defaultTimeline()}
	s.SetWindowTitle("Waraq")
	s.setWorkspaceMinimumWidth()
	s.Resize(1200, 780)
	s.SetCentralWidget(s.splitter.QWidget)
	s.splitter.SetChildrenCollapsible(false)
	s.sidebar()
	s.articleList()
	s.readerPane(open)
	s.readerWidget = s.splitter.Widget(2)
	s.stack = qt.NewQSplitter4(qt.Vertical, s.QWidget)
	s.stack.Hide()
	s.workspace = store.Workspace{Layout: columns, Splitters: make(map[string][]byte)}
	s.connectionControls()
	s.toolbar(open)
	s.splitter.SetSizes(columnSizes())
	s.splitter.SetStretchFactor(0, 1)
	s.splitter.SetStretchFactor(1, 1)
	s.splitter.SetStretchFactor(2, 1)
	s.signIn = s.newSignIn()
	s.setupShortcutBindings()
	s.OnDestroyed(func() {
		s.releaseAppTheme()
		s.cancelRequests()
		if s.pictures.stopClear != nil {
			s.pictures.stopClear()
		}
	})
	s.OnCloseEvent(func(super func(*qt.QCloseEvent), e *qt.QCloseEvent) {
		if !s.saveView(false) {
			e.Ignore()
			return
		}
		s.cancelRequests()
		super(e)
	})
	timer := qt.NewQTimer2(s.QObject)
	timer.OnTimeout(func() { s.checkDay(time.Now()); s.pendingStatus() })
	timer.Start(1000)
	s.load(items)
	s.paneTabOrder()
	s.list.SetFocus()
	s.OnChangeEvent(func(super func(*qt.QEvent), e *qt.QEvent) {
		super(e)
		if e.Type() == qt.QEvent__FontChange {
			s.sizeTimeline()
			s.sizeLibrary()
			s.setWorkspaceMinimumWidth()
			s.counts()
			s.resizeRows()
			s.heading.SetFont(s.Font())
			heading(s.heading)
			s.fitStatus()
			s.updateCompactLayout(s.Width())
			s.fitToolbar()
		}
		if e.Type() == qt.QEvent__PaletteChange || e.Type() == qt.QEvent__FontChange {
			if e.Type() == qt.QEvent__PaletteChange {
				clear(s.symbols)
				s.refreshSymbols()
				s.styleTimelinePane()
				s.styleEmpty()
				s.sizeSearch(s.search.HasFocus())
			}
			s.refreshInitials()
			s.list.Viewport().Update()
		}
		if e.Type() == qt.QEvent__PaletteChange && s.appearance.Theme == "System" && !changingAppTheme {
			s.rerender()
		}
	})
	return s
}

func (s *shell) checkDay(now time.Time) {
	if sameDay(s.day, now) {
		return
	}
	s.day = now
	s.counts()
	if s.filters[s.active].key == "today" || s.advanced.Days > 0 {
		s.update(false)
	}
	s.list.Viewport().Update()
}

func heading(label *qt.QLabel) {
	font := qt.NewQFont5(label.Font())
	defer font.Delete()
	font.SetBold(true)
	font.SetPointSizeF(font.PointSizeF() * 1.14)
	label.SetFont(font)
}

func (s *shell) pane(minimum int) *qt.QVBoxLayout {
	pane := qt.NewQWidget2()
	pane.SetMinimumWidth(minimum)
	s.splitter.AddWidget(pane)
	layout := qt.NewQVBoxLayout(pane)
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetSpacing(0)
	return layout
}

func (s *shell) sidebar() {
	layout := s.pane(174)
	s.libraryPane = s.splitter.Widget(0)
	tree := qt.NewQTreeWidget2()
	s.tree = tree
	tree.SetAccessibleName("Library")
	tree.SetHeaderHidden(true)
	tree.SetHeaderLabels([]string{"Library", "Unread"})
	tree.Header().SetStretchLastSection(false)
	tree.Header().SetSectionResizeMode2(0, qt.QHeaderView__Stretch)
	unit := tree.FontMetrics().Height()
	tree.Header().SetMinimumSectionSize(0)
	layout.SetContentsMargins(unit/3, 0, unit/3, 0)
	tree.SetVerticalScrollMode(qt.QAbstractItemView__ScrollPerItem)
	tree.SetAllColumnsShowFocus(true)
	tree.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	s.sidebarDelegate()
	s.setupFeedDragging()

	tree.Viewport().SetBackgroundRole(qt.QPalette__Window)
	tree.SetBackgroundRole(qt.QPalette__Window)
	tree.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	styleScrollBar(tree.VerticalScrollBar())
	tree.SetFrameShape(qt.QFrame__NoFrame)
	s.setupLibraryHeader(layout, unit)
	layout.AddWidget(tree.QWidget)

	s.populateTree(nil)
	tree.OnCurrentItemChanged(func(node, _ *qt.QTreeWidgetItem) {
		if node != nil && node.Type() == 0 && node.Flags()&qt.ItemIsSelectable != 0 {
			for _, v := range s.saved {
				if v.Name == node.Text(0) {
					s.applySearch(v)
					return
				}
			}
		}
		if node != nil && node.Type() >= filterType {
			only := s.filters[s.active].key == "unread" || s.unreadOnly.IsChecked()
			s.advanced = store.SearchFilter{}
			s.active = node.Type() - filterType
			s.unreadOnly.SetChecked(only && s.filters[s.active].isSubscription())
			s.filterFeeds()
			s.update(false)
		}
	})
	tree.OnItemClicked(func(node *qt.QTreeWidgetItem, _ int) {
		if node.Flags()&qt.ItemIsSelectable != 0 && s.compactPage == compactLibrary {
			s.showCompactPage(compactTimeline)
		}
	})
}

// Match the timeline's inset selection while Qt draws branches, cells and focus.
func (s *shell) sidebarDelegate() {
	tree := s.tree
	tree.OnDrawRow(func(base func(*qt.QPainter, *qt.QStyleOptionViewItem, *qt.QModelIndex), p *qt.QPainter, option *qt.QStyleOptionViewItem, index *qt.QModelIndex) {
		if !tree.SelectionModel().IsSelected(index) {
			if s.feedDropTarget != "" && s.libraryKey(tree.ItemFromIndex(index)) == s.feedDropTarget {
				palette := option.Palette()
				defer runtime.KeepAlive(palette)
				surface := selectionSurface(palette, qt.QPalette__Active, qt.QPalette__Window)
				defer surface.Delete()
				line := tree.FontMetrics().Height()
				gap := max(1, line/8)
				paintRowSelection(p, option.Rect().Adjusted(gap, gap, -gap, -gap), surface, line)
			}
			base(p, option, index)
			return
		}
		palette := option.Palette()
		defer runtime.KeepAlive(palette)
		group := qt.QPalette__Inactive
		if tree.HasFocus() && option.State()&qt.QStyle__State_Active != 0 {
			group = qt.QPalette__Active
		}
		surface := selectionSurface(palette, group, qt.QPalette__Window)
		defer surface.Delete()
		line := tree.FontMetrics().Height()
		gap := max(1, line/8)
		paintRowSelection(p, option.Rect().Adjusted(gap, gap, -gap, -gap), surface, line)

		ink := selectionInk(palette, group, qt.QPalette__WindowText, surface)
		transparent := qt.NewQColor2(qt.Transparent)
		defer transparent.Delete()
		palette.SetColor2(qt.QPalette__HighlightedText, ink)
		palette.SetColor2(qt.QPalette__Highlight, transparent)
		row := qt.NewQStyleOptionViewItem2(option)
		defer row.Delete()
		row.SetPalette(*palette)
		base(p, row, index)
	})
	delegate := qt.NewQStyledItemDelegate2(tree.QObject)
	tree.SetItemDelegate(delegate.QAbstractItemDelegate)
	delegate.OnInitStyleOption(func(super func(*qt.QStyleOptionViewItem, *qt.QModelIndex), opt *qt.QStyleOptionViewItem, index *qt.QModelIndex) {
		super(opt, index)
		if index.Flags() == qt.NoItemFlags {
			// Keep non-interactive headings legible without the disabled palette.
			opt.SetState(opt.State() | qt.QStyle__State_Enabled)
		} else if index.Column() != 1 || opt.State()&qt.QStyle__State_Selected != 0 {
			return
		}
		group := qt.QPalette__Active
		if opt.State()&qt.QStyle__State_Active == 0 {
			group = qt.QPalette__Inactive
		}
		palette := opt.Palette()
		muted := secondaryText(palette.Color(group, qt.QPalette__WindowText), palette.Color(group, qt.QPalette__Window))
		defer muted.Delete()
		palette.SetColor(group, qt.QPalette__Text, muted)
		opt.SetPalette(*palette)
		runtime.KeepAlive(palette)
	})
}

func (s *shell) connectionControls() {
	unit := s.FontMetrics().Height()
	bar := s.StatusBar()
	bar.SetSizeGripEnabled(false)
	s.status = qt.NewQLabel3("Disconnected")
	s.status.SetTextFormat(qt.PlainText)
	s.status.SetIndent(unit / 2)
	s.status.SetSizePolicy2(qt.QSizePolicy__Ignored, qt.QSizePolicy__Fixed)
	s.status.SetWordWrap(true)
	s.status.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		s.fitStatus()
	})
	s.fitStatus()
	s.status.SetAccessibleName("Account status")
	bar.AddWidget2(s.status.QWidget, 1)
	s.account = s.actionTool("Connect to FreshRSS", "Connect or disconnect your FreshRSS account", qt.QIcon_FromTheme("network-connect"), s.accountAction)
	s.bulk.undo = s.actionTool("Undo", "Undo last flag change (Ctrl+Z)", qt.QIcon_FromTheme("edit-undo"), s.undoChange)
	s.bulk.undo.Hide()
	s.pendingButton = s.actionTool("Pending Changes...", "Review and cancel unsent changes", qt.QIcon_FromTheme("view-refresh"), func() { s.showPending() })
	s.pendingButton.SetToolButtonStyle(qt.ToolButtonTextOnly)
	s.pendingButton.Hide()
	bar.AddPermanentWidget(s.pendingButton.QWidget)
	bar.AddPermanentWidget(s.bulk.undo.QWidget)
	s.bulk.undoTimer = qt.NewQTimer2(s.QObject)
	s.bulk.undoTimer.SetSingleShot(true)
	s.bulk.undoTimer.OnTimeout(s.updateUndo)
	bar.OnMessageChanged(func(string) { s.updateFooter() })
	bar.Hide()
	s.syncButton = s.actionTool("Sync now", "Refresh feeds. Changes wait one minute before upload.", s.symbol("view-refresh"), s.syncNow)
	s.syncButton.DefaultAction().SetEnabled(false)
	s.uploadTimer = qt.NewQTimer2(s.QObject)
	s.uploadTimer.SetSingleShot(true)
	s.uploadTimer.SetTimerType(qt.PreciseTimer)
	s.uploadTimer.OnTimeout(s.runNext)
	s.syncTimer = qt.NewQTimer2(s.QObject)
	s.syncTimer.OnTimeout(s.periodicRefresh)
	s.refresh = s.actionTool("Reconnect", "Sign in to update FreshRSS (Ctrl+R)", s.symbol("view-refresh"), func() {
		if s.session != nil {
			s.loadOrRetry()
			return
		}
		s.loadDemoArticle()
	})
}

func (s *shell) populateTree(subs []freshrss.Subscription) {
	tree := s.tree
	tree.BlockSignals(true)
	defer tree.BlockSignals(false)
	tree.Clear()
	s.active = 0
	s.filters = nil

	add := func(parent *qt.QTreeWidgetItem, key, name string, match func(*article) bool) *qt.QTreeWidgetItem {
		node := qt.NewQTreeWidgetItem11([]string{name}, filterType+len(s.filters))
		node.SetFlags(node.Flags() &^ (qt.ItemIsDragEnabled | qt.ItemIsDropEnabled))
		if parent == nil {
			tree.AddTopLevelItem(node)
		} else {
			parent.AddChild(node)
			parent.SetExpanded(true)
		}
		node.SetToolTip(0, html.EscapeString(name))
		node.SetToolTip(1, "Unread in loaded articles")
		node.SetTextAlignment(1, int(qt.AlignRight|qt.AlignVCenter))
		s.filters = append(s.filters, filter{key, node, match})
		return node
	}
	section := func(title string) {
		label := qt.NewQTreeWidgetItem4(tree, []string{title})
		// Keyboard navigation should skip headings in both directions.
		label.SetFlags(qt.NoItemFlags)
		label.SetFirstColumnSpanned(true)
	}
	section("Smart Feeds")
	add(nil, "all", "All articles", func(*article) bool { return true })
	add(nil, "today", "Today", func(a *article) bool { return sameDay(a.published, s.day) })
	add(nil, "unread", "Unread", func(a *article) bool { return !a.read })
	add(nil, "starred", "Starred", func(a *article) bool { return a.starred })

	add(nil, "continue", "Continue Reading", func(a *article) bool { pos, _ := s.progress(a); return pos.Max > 0 })
	add(nil, "later", "Read Later", func(a *article) bool { return s.later[a.id] })
	s.arrangeSmartFeeds()
	if len(s.saved) > 0 {
		section("Saved Searches")
		for _, v := range s.saved {
			node := qt.NewQTreeWidgetItem4(tree, []string{v.Name})
			node.SetFlags(node.Flags() &^ (qt.ItemIsDragEnabled | qt.ItemIsDropEnabled))
			node.SetToolTip(0, html.EscapeString(v.Query))
			node.SetIcon(0, s.symbol("edit-find"))
		}
	}
	section("Subscriptions")
	if subs == nil && s.session == nil {
		seen := map[string]bool{}
		for _, a := range s.items {
			if !seen[a.feed] {
				seen[a.feed] = true
				subs = append(subs, freshrss.Subscription{ID: a.feed, Title: a.feed, Folder: a.folder})
			}
		}
	}
	folders := map[string]*qt.QTreeWidgetItem{}
	for _, sub := range subs {
		folder := sub.Folder
		if folders[folder] == nil {
			label := folder
			if label == "" {
				label = "Uncategorized"
			}
			folders[folder] = add(nil, "folder:"+folder, label, func(a *article) bool { return a.folder == folder })
			if s.session != nil {
				node := folders[folder]
				node.SetFlags(node.Flags() | qt.ItemIsDropEnabled)
			}
		}
		title := sub.Title
		if title == "" {
			title = sub.ID
		}
		node := add(folders[folder], "feed:"+sub.ID, title, func(a *article) bool {
			if a.feedID == "" {
				return a.feed == sub.Title && a.folder == folder
			}
			return a.feedID == sub.ID
		})
		if s.session != nil {
			node.SetFlags(node.Flags() | qt.ItemIsDragEnabled)
		}
	}
	s.addLabelSidebar(section, add)
	s.sidebarSymbols()
	s.sizeLibrary()
	s.resetFeedIcons()
	s.loadFeedIcons()
	tree.SetCurrentItem(s.filters[0].node)
}

// Explicit item sizes must follow system font changes as well as startup.
func (s *shell) sizeLibrary() {
	tree := s.tree
	unit := tree.FontMetrics().Height()
	s.libraryPane.SetMinimumWidth(max(174, 9*unit))
	tree.SetIndentation(unit * 7 / 8)
	icons := qt.NewQSize2(unit*9/8, unit*9/8)
	defer icons.Delete()
	tree.SetIconSize(icons)
	row := qt.NewQSize2(1, unit*2)
	defer row.Delete()
	for _, f := range s.filters {
		f.node.SetSizeHint(0, row)
	}
	font := qt.NewQFont5(tree.Font())
	defer font.Delete()
	font.SetWeight(qt.QFont__DemiBold)
	if font.PointSizeF() > 0 {
		font.SetPointSizeF(font.PointSizeF() * 0.92)
	}
	for i := range tree.TopLevelItemCount() {
		label := tree.TopLevelItem(i)
		if label.Type() >= filterType {
			continue
		}
		height := unit * 5 / 2
		if i == 0 {
			height -= unit / 2
		}
		size := qt.NewQSize2(1, height)
		label.SetSizeHint(0, size)
		size.Delete()
		label.SetFont(0, font)
	}
}

func sameDay(published, now time.Time) bool {
	date := published.In(now.Location())
	return date.Year() == now.Year() && date.YearDay() == now.YearDay()
}

func (s *shell) updateHeading() {
	name := s.filters[s.active].node.Text(0)
	s.searchScope()
	s.heading.SetAccessibleName(name)
	s.heading.SetToolTip(html.EscapeString(name))
	s.heading.SetText(s.heading.FontMetrics().ElidedText(name, qt.ElideRight, s.heading.Width()))
}

func (s *shell) articleList() {
	layout := s.pane(222)
	s.listPane = s.splitter.Widget(1)
	s.listPane.SetAutoFillBackground(true)
	s.listPane.SetBackgroundRole(qt.QPalette__Base)
	unit := s.FontMetrics().Height()
	header := qt.NewQWidget2()
	header.SetSizePolicy2(qt.QSizePolicy__Preferred, qt.QSizePolicy__Maximum)
	s.tools.header = header
	line := qt.NewQHBoxLayout(header)
	line.SetContentsMargins(unit*3/4, unit/8, unit/4, unit/8)
	line.SetSpacing(unit / 6)
	caption := qt.NewQVBoxLayout2()
	caption.SetSpacing(0)
	s.heading = qt.NewQLabel2()
	s.heading.SetTextFormat(qt.PlainText)
	s.heading.SetSizePolicy2(qt.QSizePolicy__Ignored, qt.QSizePolicy__Preferred)
	heading(s.heading)
	s.heading.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		s.updateHeading()
	})
	caption.AddWidget(s.heading.QWidget)
	s.total = qt.NewQLabel2()
	s.total.SetSizePolicy2(qt.QSizePolicy__Ignored, qt.QSizePolicy__Preferred)
	caption.AddWidget(s.total.QWidget)
	line.AddLayout2(caption.QLayout, 1)
	s.unreadOnly = tool("Unread only", "Show only unread articles in this view", s.symbol("view-filter"))
	s.unreadOnly.SetAccessibleName("Unread only")
	s.unreadOnly.SetCheckable(true)
	s.unreadOnly.SetToolButtonStyle(qt.ToolButtonIconOnly)
	s.unreadOnly.OnClicked(func() {
		s.advanced.ReadOnly = false
		s.update(false)
		if s.list.IsVisible() {
			s.list.SetFocus()
		}
	})
	s.preview = s.actionTool("Open Article", "Open the displayed article (Enter)", s.symbol("document-open"), s.openPreview)
	s.preview.SetAccessibleName("Open Article")
	s.preview.SetToolButtonStyle(qt.ToolButtonIconOnly)
	line.AddWidget(s.preview.QWidget)
	line.AddWidget(s.unreadOnly.QWidget)
	line.AddWidget(s.timelineOptions().QWidget)
	layout.AddWidget(header)
	s.setupSearch()
	s.sizeTimeline()
	s.styleTimelinePane()
	layout.AddWidget2(s.timelineEmptyPane(unit), 1)

	list := qt.NewQListWidget2()
	s.list = list
	list.SetAccessibleName("Articles")
	list.SetSelectionMode(qt.QAbstractItemView__ExtendedSelection)
	list.SetFrameShape(qt.QFrame__NoFrame)
	list.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	styleScrollBar(list.VerticalScrollBar())
	list.SetVerticalScrollMode(qt.QAbstractItemView__ScrollPerPixel)
	list.SetMouseTracking(true)
	s.styleRows()
	layout.AddWidget(list.QWidget)
	list.OnItemSelectionChanged(s.selectionChanged)
	s.search.OnTextChanged(s.searchChanged)
	s.search.OnReturnPressed(func() {
		if s.index.cancel != nil {
			s.update(false)
		}
		s.rememberSearch()
		list.SetFocus()
		s.openPreview()
	})
}

func (s *shell) styleTimelinePane() {
	base := s.Palette()
	defer runtime.KeepAlive(base)
	palette := qt.NewQPalette()
	defer palette.Delete()
	color := qt.NewQColor()
	defer color.Delete()
	for group := qt.QPalette__Active; group < qt.QPalette__NColorGroups; group++ {
		window, paper := base.Color(group, qt.QPalette__Window), base.Color(group, qt.QPalette__Base)
		color.SetRgb((window.Red()+paper.Red())/2, (window.Green()+paper.Green())/2, (window.Blue()+paper.Blue())/2)
		palette.SetColor(group, qt.QPalette__Base, color)
		palette.SetColor(group, qt.QPalette__Window, color)
	}
	s.listPane.SetPalette(palette)
	s.styleTimelineLabel(s.total)
}

func (s *shell) styleTimelineLabel(label *qt.QLabel) {
	base := s.listPane.Palette()
	defer runtime.KeepAlive(base)
	palette := qt.NewQPalette()
	defer palette.Delete()
	ink := secondaryText(base.ColorWithCr(qt.QPalette__Text), base.ColorWithCr(qt.QPalette__Base))
	defer ink.Delete()
	palette.SetColor2(qt.QPalette__WindowText, ink)
	label.SetPalette(palette)
}

func (s *shell) styleEmpty() {
	s.styleTimelineLabel(s.empty)
}

func (s *shell) sizeTimeline() {
	unit := s.FontMetrics().Height()
	s.listPane.SetMinimumWidth(max(222, 10*unit))
	caption := rowCaption(s.Font())
	defer caption.Delete()
	s.total.SetFont(caption)
	s.search.SetMinimumHeight(2 * unit)
	s.search.SetMinimumWidth(7 * unit)
	s.sizeSearch(s.search.HasFocus())
}

// The custom delegate paints metadata that a screen reader cannot infer
// from the title alone.
func (a *article) labelRow(row *qt.QListWidgetItem) {
	state := "Unread"
	if a.read {
		state = "Read"
	}
	if a.starred {
		state += ", starred"
	}
	description := []string{a.name, a.feed}
	if hasPublicationDate(a.published) {
		description = append(description, a.published.Local().Format("2 Jan 2006, 15:04"))
	}
	label := qt.NewQVariant14(strings.Join(append(description, state), ", "))
	defer label.Delete()
	row.SetData(int(qt.AccessibleTextRole), label)
}

// load accepts a newest-first snapshot. Reuse the document when its article
// hasn't changed, even if another row has taken its old position.
func (s *shell) load(items []article) {
	s.stopSearch()
	s.index.query = ""
	items = s.ordered(items)
	scroll := s.list.VerticalScrollBar()
	old := scroll.Value()
	// Keep the first visible article at the same offset when a refresh
	// inserts rows above it. At the top, show new arrivals immediately.
	var anchorID string
	var offset int
	if old > 0 && s.list.Count() == len(s.items) {
		if top := s.list.ItemAt2(0, 0); top != nil {
			anchorID = s.items[s.list.Row(top)].id
			offset = s.timelineArticleTop(top)
		}
	}
	// A flag-only refresh should leave the existing Qt rows, selection
	// model and accessibility objects in place.
	prior := s.items
	reuse := s.current != nil && s.list.Count() == len(items) && slices.EqualFunc(prior, items, func(a, b article) bool { return a.id == b.id })
	s.list.BlockSignals(true)
	var focusID string
	if !reuse && s.list.Count() > 0 {
		if row := s.list.CurrentRow(); len(s.bulk.selected) > 1 && row >= 0 {
			focusID = prior[row].id
		}
		s.list.Clear()
		s.timelineSectionRows = nil
	}
	var anchor *qt.QListWidgetItem
	s.items = items
	previous := s.current
	s.current = nil
	size := qt.NewQSize2(1, s.rowHeight())
	defer size.Delete()
	for i := range items {
		a := &items[i]
		var row *qt.QListWidgetItem
		if reuse {
			row = s.list.Item(i)
		} else {
			row = qt.NewQListWidgetItem7(a.name, s.list)
			row.SetSizeHint(size)
			if focusID != "" && a.id == focusID {
				s.list.SetCurrentRow2(i, qt.QItemSelectionModel__NoUpdate)
			}
		}
		if anchorID != "" && a.id == anchorID {
			anchor = row
		}
		if !reuse || prior[i].name != a.name {
			row.SetText(a.name)
			row.SetToolTip(html.EscapeString(a.name))
		}
		if !reuse || prior[i] != *a {
			a.labelRow(row)
		}
		if previous != nil && previous.id == a.id {
			s.current = a
			// A refresh snapshot can predate the completion of a page request.
			if a.original == previous.original && a.readerHTML == "" {
				a.readerHTML, a.readerText = previous.readerHTML, previous.readerText
			}
			if previous.original != a.original && s.full.page.on {
				// A stale Reader View must not override the saved feed offset.
				s.render()
			} else if previous.feedID != a.feedID || previous.original != a.original || previous.html != a.html || previous.enclosures != a.enclosures ||
				previous.name != a.name || previous.feed != a.feed || previous.websiteURL != a.websiteURL ||
				previous.author != a.author || !previous.published.Equal(a.published) {
				s.rerender()
			}
		}
		if pos, ok := s.positions[a.id]; ok && a.readerHTML == "" && pos.Reader.Max != 0 {
			pos.Reader = store.Position{}
			s.positions[a.id] = pos
		}
	}
	s.list.BlockSignals(false)
	if s.current == nil || s.current.read {
		s.readingID = ""
	}
	s.pruneHistory()
	s.update(true)
	if anchor != nil && !anchor.IsHidden() {
		s.list.DoItemsLayout()
		scroll.SetValue(scroll.Value() + s.timelineArticleTop(anchor) - offset)
	} else if previous != nil && s.current != nil && previous.id == s.current.id {
		s.list.DoItemsLayout()
		scroll.SetValue(old)
	}
}

// A new filter starts with matching rows. While reading, keep the current
// row through read-state changes without bypassing the feed or search.
func (s *shell) update(keepOpen bool) {
	// Qt previews a clicked row on press. Wait for navigation to settle before
	// removing the previous row, so the click lands on the intended article.
	if id := s.readingID; id != "" && !s.bulk.saving &&
		(s.current == nil || s.current.id != id || !keepOpen && s.currentVisit() == nil) {
		s.readingID = ""
		s.commitChange(flagChange{[]string{id}, freshrss.Read, true}, articleLeave)
		if !keepOpen {
			s.counts()
		}
	}
	if s.filters[s.active].key == "continue" {
		s.rememberPosition()
	}
	s.list.BlockSignals(true)
	if keepOpen {
		s.counts()
	} else {
		s.bulk.selected = nil
	}
	filter := s.filters[s.active]
	query := searchKey(strings.TrimSpace(s.search.Text()))
	results := s.searchRows(query)
	only := s.unreadOnly.IsChecked()
	s.unreadOnly.SetVisible(filter.key != "unread")
	capture := !keepOpen || s.bulk.initial == nil
	if capture {
		s.bulk.initial = make(map[string]bool)
	}
	s.bulk.unreadRows = s.bulk.unreadRows[:0]
	first, selected, matches, unread := -1, -1, 0, 0
	var sections timelineSections
	for i := range s.items {
		a := &s.items[i]
		keep := keepOpen && a == s.current
		inScope := filter.match(a) || (keep && filter.key == "unread")
		show := inScope && s.matchesAdvanced(a) && (!only || !a.read || keep) &&
			(query == "" || results[i].hit)
		row := s.list.Item(i)
		row.SetHidden(!show)
		if !show {
			continue
		}
		sections.add(i, a.published, s.day.Location())
		matches++
		if capture {
			s.bulk.initial[a.id] = true
		}
		if !a.read {
			s.bulk.unreadRows = append(s.bulk.unreadRows, i)
			unread++
		}
		if first < 0 {
			first = i
		}
		if a == s.current {
			selected = i
		}
	}
	s.setTimelineSections(sections.rows)
	title := fmt.Sprintf("%s  (%d)", filter.node.Text(0), matches)
	s.updateHeading()
	s.total.SetText(fmt.Sprintf("%d unread", unread))
	if query != "" || s.advanced != (store.SearchFilter{}) {
		if matches == 1 {
			s.total.SetText("1 result")
		} else {
			s.total.SetText(fmt.Sprintf("%d results", matches))
		}
	} else if filter.key == "continue" {
		s.total.SetText(fmt.Sprintf("%d in progress", matches))
	} else if filter.key == "later" {
		s.total.SetText(fmt.Sprintf("%d saved", matches))
	} else if unread == 0 && matches > 0 {
		s.total.SetText("All read")
	}
	s.bulk.summary = s.total.Text()
	s.bulk.matches, s.bulk.unread = matches, unread
	s.total.SetToolTip(html.EscapeString(title))
	s.heading.SetToolTip(html.EscapeString(title))
	s.emptyPane.SetVisible(matches == 0)
	if matches == 0 {
		s.updateTimelineEmpty(filter.key, query, only)
	}
	s.list.SetVisible(matches != 0)
	if selected < 0 && (!keepOpen || s.current == nil) {
		selected = first
		s.leaveArticle()
		s.current = nil
		if first >= 0 {
			s.current = &s.items[first]
		}
		s.render()
	}
	if !keepOpen && s.readerMatch(query) && !s.full.page.on {
		s.switchReader()
	}
	s.restoreSelection(selected)
	s.list.BlockSignals(false)
	s.list.Viewport().Update()
	s.updateActions()
	if s.compactPage == compactReader && s.current == nil {
		s.showCompactPage(compactTimeline)
	}
}

// Count the whole cache once, even when there are many subscriptions.
func (s *shell) counts() {
	counts := make(map[string]int, len(s.filters))
	for i := range s.items {
		a := &s.items[i]
		if pos, _ := s.progress(a); pos.Max > 0 {
			counts["continue"]++
		}
		if s.later[a.id] {
			counts["later"]++
		}
		if a.read {
			continue
		}
		counts["all"]++
		counts["unread"]++
		s.countArticleLabels(counts, a.id)
		if sameDay(a.published, s.day) {
			counts["today"]++
		}
		if a.starred {
			counts["starred"]++
		}
		counts["folder:"+a.folder]++
		feed := a.feedID
		if feed == "" && s.session == nil {
			feed = a.feed
		}
		counts["feed:"+feed]++
	}
	// Reserve enough room for the largest count, including large offline caches.
	metrics := s.tree.FontMetrics()
	width := metrics.HorizontalAdvance(fmt.Sprint(max(99, counts["all"]))) + metrics.Height()*3/4
	if width != s.tree.ColumnWidth(1) {
		s.tree.SetColumnWidth(1, width)
	}
	for _, f := range s.filters {
		count := ""
		if n := counts[f.key]; n > 0 {
			count = fmt.Sprint(n)
		}
		if count == f.node.Text(1) && f.node.Data(0, int(qt.AccessibleTextRole)).IsValid() {
			continue
		}
		f.node.SetText(1, count)
		unit := "unread"
		if f.key == "continue" || f.key == "later" {
			unit = "articles"
			f.node.SetToolTip(1, "Articles saved locally")
		}
		label := qt.NewQVariant14(fmt.Sprintf("%s, %d %s", f.node.Text(0), counts[f.key], unit))
		f.node.SetData(0, int(qt.AccessibleTextRole), label)
		label.Delete()
	}
	s.filterFeeds()
}

// Keep the current feed and its folder reachable after the last unread
// article is opened. Smart feeds are always available.
func (s *shell) filterFeeds() {
	hide := s.hideReadFeeds.IsChecked()
	parentIndex := -1
	if parent := s.filters[s.active].node.Parent(); parent != nil {
		parentIndex = parent.Type() - filterType
	}
	for i, f := range s.filters {
		if !strings.HasPrefix(f.key, "feed:") && !strings.HasPrefix(f.key, "folder:") {
			continue
		}
		selected := i == s.active || i == parentIndex
		hidden := hide && !selected && f.node.Text(1) == ""
		if f.node.IsHidden() != hidden {
			f.node.SetHidden(hidden)
		}
	}
}

func (s *shell) updateActions() {
	s.readerActions()
	s.updateHistoryActions()
	s.findOpen.SetEnabled(s.current != nil)
	s.findForward.SetEnabled(s.current != nil)
	s.findBackward.SetEnabled(s.current != nil)
	a := s.current
	s.saveArticle.SetEnabled(a != nil)
	s.saveArticlePDF.SetEnabled(a != nil)
	s.preview.SetVisible(a != nil && !a.read && s.currentVisit() == nil && len(s.bulk.selected) < 2)
	s.preview.DefaultAction().SetEnabled(!s.bulk.saving && a != nil && len(s.bulk.selected) < 2)
	s.goFeed.SetEnabled(s.sourceKey() != "")
	s.readLater.SetEnabled(a != nil && len(s.bulk.selected) < 2)
	s.readLater.SetChecked(a != nil && s.later[a.id])
	s.focusAction.SetEnabled(a != nil)
	if a == nil {
		s.focusAction.SetChecked(false)
	}
	s.updateFlagActions()
	hasLink := a != nil && reader.WebLink(a.original)
	s.original.DefaultAction().SetEnabled(hasLink)
	s.copyLink.SetEnabled(hasLink)
	s.share.MenuAction().SetEnabled(hasLink)
	s.previous.DefaultAction().SetEnabled(s.adjacent(-1) >= 0)
	s.next.DefaultAction().SetEnabled(s.adjacent(1) >= 0)
	s.nextUnread.DefaultAction().SetEnabled(s.unreadRow() >= 0)
}

func (s *shell) previewRow(row int) bool {
	if row < 0 || row >= len(s.items) || s.list.Item(row).IsHidden() {
		return false
	}
	a := &s.items[row]
	if s.current != a {
		s.leaveArticle()
		s.current = a
		s.render()
	}
	return true
}

func (s *shell) selectRow(row int) {
	if s.bulk.saving || !s.previewRow(row) {
		return
	}
	s.bulk.selected = nil
	if s.session != nil && s.session.readerFeeds[s.current.feedID] && !s.full.page.on && s.full.page.cancel == nil {
		s.toggleReader()
	}
	// Re-clicking an open article must not undo an explicit Mark Unread.
	opening := s.currentVisit() == nil
	s.recordVisit()
	s.updateAfterChange()
	if opening && !s.current.read && s.readOnLeave.IsChecked() {
		s.readingID = s.current.id
	}
}

// Focus can move to a hidden row as Qt changes selection after filtering.
// An explicit Open must always refer to the displayed preview.
func (s *shell) openPreview() {
	for i := range s.items {
		if &s.items[i] == s.current {
			s.selectRow(i)
			s.showCompactPage(compactReader)
			return
		}
	}
}
