package main

import (
	"maps"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

const (
	columns  = "columns"
	stacked  = "stacked"
	mirrored = "mirrored"
)

type compactPage int

const (
	compactOff compactPage = iota
	compactTimeline
	compactLibrary
	compactReader
)

var workspaceLayouts = []struct{ key, label string }{
	{columns, "Three columns"},
	{stacked, "Article below timeline"},
	{mirrored, "Library on right"},
}

// QSplitter clamps each size to the pane minimum before scaling. Use
// weights large enough to keep the proportions even at large font sizes.
func columnSizes() []int {
	return []int{1700, 2500, 5800}
}

// Size new windows in logical pixels, leaving room for window decorations.
func fitWindow(window *qt.QWidget, width, height int) {
	width, height = fittedWindowSize(window, width, height)
	window.Resize(width, height)
}

func fittedWindowSize(window *qt.QWidget, width, height int) (int, int) {
	available := window.Screen().AvailableSize()
	unit := window.FontMetrics().LineSpacing()
	return min(width, available.Width()-2*unit), min(height, available.Height()-4*unit)
}

func (s *shell) fitWorkspace() {
	width, height := fittedWindowSize(s.QWidget, s.Width(), s.Height())
	// Drop the extra pane minimums before asking Qt to fit a small screen.
	s.updateCompactLayout(width)
	s.Resize(width, height)
}

func (s *shell) setWorkspaceMinimumWidth() {
	// Leave room for compact navigation and Search. The full splitter
	// minimum would prevent the window from reaching its compact layout.
	s.SetMinimumWidth(max(320, 13*s.FontMetrics().Height()))
}

func (s *shell) layoutCommands() {
	menu := qt.NewQMenu4("Layout", s.QWidget)
	s.layoutMenu = menu
	s.tools.configure = qt.NewQAction5("Configure Toolbar...", s.QObject)
	s.tools.configure.SetIcon(qt.QIcon_FromTheme("configure-toolbars"))
	s.tools.configure.OnTriggered(func() {
		w := &s.workspace
		options := toolbarOptions{
			compact: w.CompactToolbar, widthPercent: w.ToolbarWidthPercent, hiddenControls: s.hiddenToolbarControls(),
		}
		configureToolbar(s.settingsParent(), s.toolbarChoices(*w), s.tools.defaults, options, func(choices []toolbarChoice, options toolbarOptions) {
			w.ToolbarWidthPercent = options.widthPercent
			w.HiddenToolbarControls = options.hiddenControls
			s.applyToolbar(choices, options.compact)
		})
	})
	group := qt.NewQActionGroup(menu.QObject)
	s.layouts = make(map[string]*qt.QAction)
	for _, layout := range workspaceLayouts {
		a := qt.NewQAction5(layout.label, menu.QObject)
		a.SetCheckable(true)
		group.AddAction(a)
		menu.AddAction(a)
		s.layouts[layout.key] = a
		a.SetChecked(layout.key == columns)
		a.OnTriggered(func() {
			if layout.key != s.workspace.Layout {
				s.savePanes()
				s.arrangePanes(layout.key)
			}
		})
	}
	menu.AddSeparator()
	s.resetPanes = qt.NewQAction5("Reset Pane Sizes", menu.QObject)
	s.resetPanes.OnTriggered(func() {
		delete(s.workspace.Splitters, s.workspace.Layout)
		if s.workspace.Layout == stacked {
			delete(s.workspace.Splitters, "vertical")
		}
		s.arrangePanes(s.workspace.Layout)
	})
	menu.AddAction(s.resetPanes)
}

func (s *shell) savePanes() {
	if s.compactPage != compactOff {
		return
	}
	w := &s.workspace
	w.Splitters[w.Layout] = s.splitter.SaveState()
	if w.Layout == stacked {
		w.Splitters["vertical"] = s.stack.SaveState()
	}
}

func (s *shell) restoreWorkspace(v store.View) {
	s.workspace = v.Workspace
	s.hideReadFeeds.SetChecked(v.Workspace.HideReadFeeds)
	s.workspace.Splitters = maps.Clone(v.Workspace.Splitters)
	s.workspace.Shortcuts = maps.Clone(v.Workspace.Shortcuts)
	if s.workspace.Splitters == nil {
		s.workspace.Splitters = make(map[string][]byte)
	}
	if len(s.workspace.Splitters[columns]) == 0 && len(v.Splitter) > 0 {
		s.workspace.Splitters[columns] = v.Splitter
	}
	s.arrangePanes(v.Workspace.Layout)
	s.applyToolbar(s.toolbarChoices(v.Workspace), v.Workspace.CompactToolbar)
	s.applyShortcuts(s.workspace.Shortcuts)
}

func (s *shell) paneTabOrder() {
	qt.QWidget_SetTabOrder(s.subscribe.QWidget, s.tree.QWidget)
	qt.QWidget_SetTabOrder(s.tree.QWidget, s.search.QWidget)
	qt.QWidget_SetTabOrder(s.search.QWidget, s.list.QWidget)
	qt.QWidget_SetTabOrder(s.list.QWidget, s.media.button.QWidget)
	qt.QWidget_SetTabOrder(s.media.button.QWidget, s.view.QWidget)
}

// F9 and F11 can change line wrapping. Measure the laid-out document on
// both sides of the resize, since Qt estimates the range for long stories.
func (s *shell) showPanes(library, timeline bool) {
	pos := s.scrollPosition()
	s.setPaneVisibility(library, timeline)
	s.splitter.Refresh()
	if s.workspace.Layout == stacked {
		s.stack.Refresh()
	}
	s.fitToolbar()
	s.scrollToPosition(pos)
}

func (s *shell) setPaneVisibility(library, timeline bool) {
	reader := true
	if s.compactPage != compactOff {
		library = s.compactPage == compactLibrary
		timeline = s.compactPage == compactTimeline
		reader = s.compactPage == compactReader
	}
	s.libraryPane.SetVisible(library)
	s.listPane.SetVisible(timeline)
	s.readerWidget.SetVisible(reader)
}

func (s *shell) compactPageForWidth(width int, layout string) compactPage {
	handle := s.splitter.HandleWidth()
	timeline, reader := s.listPane.MinimumWidth(), s.readerWidget.MinimumWidth()
	expandedWidth := s.libraryPane.MinimumWidth() + timeline + reader + 2*handle
	if layout == stacked {
		expandedWidth = s.libraryPane.MinimumWidth() + max(timeline, reader) + handle
	}
	if width >= max(expandedWidth, 680, min(800, 42*s.FontMetrics().Height())) {
		return compactOff
	}
	if s.compactPage != compactOff {
		return s.compactPage
	}
	if s.current != nil && (s.focusAction.IsChecked() || s.view.HasFocus() || s.find.bar.IsVisible()) {
		return compactReader
	}
	if s.tree.HasFocus() {
		return compactLibrary
	}
	return compactTimeline
}

func (s *shell) updateCompactLayout(width int) {
	page := s.compactPageForWidth(width, s.workspace.Layout)
	if page == s.compactPage {
		return
	}
	if page == compactOff {
		s.arrangePanes(s.workspace.Layout)
		return
	}
	s.savePanes()
	s.compactPage = page
	s.showPanes(false, false)
}

func (s *shell) showCompactPage(page compactPage) {
	if s.compactPage == compactOff || s.compactPage == page || page == compactReader && s.current == nil {
		return
	}
	s.compactPage = page
	s.showPanes(false, false)
	switch page {
	case compactLibrary:
		s.tree.SetFocus()
	case compactTimeline:
		s.focusTimeline()
	case compactReader:
		s.view.SetFocus()
	}
}

func (s *shell) focusTimeline() {
	if s.list.IsVisible() {
		s.list.SetFocus()
	} else if s.current != nil && s.view.IsVisible() {
		s.view.SetFocus()
	} else if s.emptyAction.IsVisible() {
		s.emptyAction.SetFocus()
	} else if s.search.IsVisible() {
		s.search.SetFocus()
	}
}

// Move the same three panes so layout switches never reload articles, issue
// requests, change selection or add history entries.
func (s *shell) arrangePanes(name string) {
	if s.layouts[name] == nil {
		name = columns
	}
	focus := s.FocusWidget()
	pos := s.scrollPosition()
	oldHeight := s.rowHeight()
	top := s.list.VerticalScrollBar().Value()
	s.SetUpdatesEnabled(false)
	defer s.SetUpdatesEnabled(true)
	s.compactPage = s.compactPageForWidth(s.Width(), name)
	s.workspace.Layout = name
	s.layouts[name].SetChecked(true)
	restore := func(split *qt.QSplitter, key string, orientation qt.Orientation, sizes []int) {
		for i := range sizes {
			split.SetStretchFactor(i, 1)
		}
		state := s.workspace.Splitters[key]
		if len(state) == 0 || !split.RestoreState(state) || split.Orientation() != orientation {
			split.SetOrientation(orientation)
			split.SetSizes(sizes)
		}
		split.SetChildrenCollapsible(false)
		split.Refresh()
	}
	if name == stacked {
		s.splitter.AddWidget(s.stack.QWidget)
		s.stack.AddWidget(s.listPane)
		s.stack.AddWidget(s.readerWidget)
		s.stack.Show()
	} else {
		if s.stack.Count() > 0 {
			s.splitter.AddWidget(s.listPane)
			s.splitter.AddWidget(s.readerWidget)
			s.stack.Hide()
			s.stack.SetParent(s.QWidget)
		}
		if name == mirrored {
			s.splitter.InsertWidget(0, s.listPane)
			s.splitter.InsertWidget(0, s.readerWidget)
		} else {
			s.splitter.InsertWidget(0, s.listPane)
			s.splitter.InsertWidget(0, s.libraryPane)
		}
	}
	s.setPaneVisibility(s.showLibraryAction.IsChecked() && !s.focusAction.IsChecked(), !s.focusAction.IsChecked())
	switch name {
	case stacked:
		restore(s.splitter, name, qt.Horizontal, []int{201, 995})
		restore(s.stack, "vertical", qt.Vertical, []int{265, 425})
	case mirrored:
		restore(s.splitter, name, qt.Horizontal, []int{663, 328, 201})
	default:
		restore(s.splitter, name, qt.Horizontal, columnSizes())
	}
	s.paneTabOrder()
	s.fitToolbar()
	if focus != nil && focus.IsVisible() {
		focus.SetFocus()
	}
	s.list.VerticalScrollBar().SetValue(top)
	if oldHeight != s.rowHeight() {
		s.resizeRows()
	} else {
		s.list.DoItemsLayout()
	}
	s.scrollToPosition(pos)
}

// In the mirrored layout the library is to the right of the timeline.
func (s *shell) paneKey(event *qt.QKeyEvent) qt.Key {
	key := qt.Key(event.Key())
	if s.workspace.Layout == mirrored && s.compactPage == compactOff {
		switch key {
		case qt.Key_Left:
			return qt.Key_Right
		case qt.Key_Right:
			return qt.Key_Left
		}
	}
	return key
}
