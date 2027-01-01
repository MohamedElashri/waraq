package main

import (
	"slices"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func checkWorkspace(t *testing.T) {
	t.Helper()
	checkWindowFit(t)
	checkWindowControls(t)
	checkStackedCompactWidth(t)
	checkPaneReflow(t)
	events := qt.QCoreApplication_ProcessEvents
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events()
	defaults := s.splitter.Sizes()
	total := defaults[0] + defaults[1] + defaults[2]
	for i, share := range []int{17, 25, 58} {
		if diff := defaults[i] - total*share/100; diff < -1 || diff > 1 {
			t.Fatalf("unexpected three-column proportions: %v", defaults)
		}
	}
	key := func(k qt.Key) {
		t.Helper()
		e := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(k), qt.NoModifier)
		defer e.Delete()
		qt.QCoreApplication_SendEvent(qt.QApplication_FocusWidget().QObject, e.QEvent)
		events()
	}
	switchTo := func(layout string) {
		t.Helper()
		s.layouts[layout].Trigger()
		events()
		if s.workspace.Layout != layout || !s.layouts[layout].IsChecked() || !s.view.IsVisible() {
			t.Fatalf("failed to switch to %s", layout)
		}
	}
	s.splitter.SetSizes([]int{240, 350, 610})
	events()
	original := s.splitter.Sizes()
	legacy := s.splitter.SaveState()
	s.selectRow(1)
	s.list.Item(2).SetSelected(true)
	s.list.SetFocus()
	events()
	bar := s.view.VerticalScrollBar()
	bar.SetValue(s.articleRange() / 3)
	height := s.rowHeight()
	switchTo(stacked)
	if s.splitter.Count() != 2 || s.stack.Count() != 2 || s.stack.IndexOf(s.listPane) != 0 || s.stack.IndexOf(s.readerWidget) != 1 || s.stack.Orientation() != qt.Vertical || s.rowHeight() >= height || !s.list.HasFocus() {
		t.Fatalf("stacked layout has wrong panes, row height or focus: %v %v %v", s.splitter.Sizes(), s.stack.Sizes(), s.list.HasFocus())
	}
	if got, want := bar.Value(), s.articleRange()/3; got < want-2 || got > want+2 {
		t.Fatalf("stacked position %d, want about %d", got, want)
	}
	s.stack.SetSizes([]int{220, 470})
	s.splitter.SetSizes([]int{270, 930})
	events()
	outer, vertical := s.splitter.Sizes(), s.stack.Sizes()
	switchTo(mirrored)
	if s.splitter.IndexOf(s.readerWidget) != 0 || s.splitter.IndexOf(s.libraryPane) != 2 || s.splitter.IndexOf(s.listPane) != 1 || len(s.list.SelectedItems()) != 2 || s.current.id != "lake" || len(s.history.visits) != 1 || s.items[2].read {
		t.Fatal("mirroring changed selection, history or flags")
	}
	s.splitter.SetSizes([]int{640, 310, 250})
	events()
	mirror := s.splitter.Sizes()
	key(qt.Key_Left)
	if !s.view.HasFocus() {
		t.Fatal("Left should reach the reader from the mirrored timeline")
	}
	key(qt.Key_Right)
	key(qt.Key_Right)
	if !s.tree.HasFocus() {
		t.Fatal("Right should reach the library in the mirrored layout")
	}
	key(qt.Key_Left)
	if !s.list.HasFocus() {
		t.Fatal("Left should return to the timeline")
	}
	switchTo(columns)
	if !slices.Equal(s.splitter.Sizes(), original) {
		t.Fatalf("lost column widths: %v want %v", s.splitter.Sizes(), original)
	}
	switchTo(stacked)
	if !slices.Equal(s.splitter.Sizes(), outer) || !slices.Equal(s.stack.Sizes(), vertical) {
		t.Fatalf("lost stacked sizes: %v %v want %v %v", s.splitter.Sizes(), s.stack.Sizes(), outer, vertical)
	}
	s.showLibraryAction.Trigger()
	s.focusAction.Trigger()
	switchTo(mirrored)
	if s.tree.IsVisible() || s.list.IsVisible() || !s.view.HasFocus() {
		t.Fatal("switching layouts left reading mode")
	}
	s.focusAction.Trigger()
	if s.tree.IsVisible() || !s.list.IsVisible() {
		t.Fatal("F11 changed the sidebar preference")
	}
	s.showLibraryAction.Trigger()
	events()
	if !slices.Equal(s.splitter.Sizes(), mirror) {
		t.Fatalf("F9/F11 lost mirror widths: %v want %v", s.splitter.Sizes(), mirror)
	}
	switchTo(stacked)
	s.tools.configure.Trigger()
	events()
	dialog := qt.QApplication_ActiveModalWidget()
	if dialog == nil || dialog.WindowTitle() != "Configure Toolbar" {
		t.Fatal("missing toolbar dialog")
	}
	dialog.Close()
	s.ActivateWindow()
	events()
	custom := s.toolbarChoices(store.Workspace{ToolbarOrder: []string{"star", "star", "obsolete", "back", "read"}, HiddenTools: []string{"read", "obsolete"}})
	if len(custom) != len(s.tools.defaults) || custom[0].id != "star" || !custom[2].hidden {
		t.Fatal("invalid toolbar settings lost known actions")
	}
	s.applyToolbar(custom, true)
	s.list.SetFocus()
	events()
	if s.read.IsVisible() || !s.read.DefaultAction().IsEnabled() || !s.read.DefaultAction().IsVisible() || s.star.X() >= s.tools.slots["back"].button.X() {
		t.Fatal("toolbar customization changed shared actions or lost order")
	}
	key(qt.Key_M)
	if !s.current.read {
		t.Fatal("hiding a button disabled its shortcut")
	}
	for _, width := range []int{610, 850, 1200} {
		s.Resize(width, 780)
		events()
		if !s.search.IsVisible() || !s.tools.menu.IsVisible() || s.read.IsVisible() {
			t.Fatalf("lost pinned controls or restored hidden button at %d", width)
		}
	}
	// A narrow window should still show an explicitly chosen small subset.
	s.Resize(610, 780)
	short := slices.Clone(s.tools.defaults)
	for i, choice := range short {
		short[i].hidden = choice.id != "size" && choice.id != "mode"
	}
	s.applyToolbar(short, false)
	events()
	if !s.tools.slots["size"].button.IsVisible() || !s.tools.slots["mode"].button.IsVisible() || !s.tools.menu.IsVisible() {
		t.Fatal("narrow window hid commands despite sufficient space")
	}
	s.applyToolbar(custom, true)
	s.workspace.ToolbarWidthPercent = 60
	s.workspace.HiddenToolbarControls = []string{"library", "images"}
	for _, width := range []int{610, 1200} {
		s.Resize(width, 780)
		s.fitToolbar()
		events()
		if s.tools.bar.Width() != s.Width()*60/100 || !s.search.IsVisible() || !s.tools.menu.IsVisible() || s.tools.library.IsVisible() {
			t.Fatalf("custom toolbar width or controls did not survive resize to %d (toolbar %d)", s.Width(), s.tools.bar.Width())
		}
	}
	s.workspace.ToolbarWidthPercent = minToolbarWidthPercent
	s.Resize(610, 780)
	events()
	if toolbar := s.tools.bar; toolbar.Width() >= s.Width() || !s.search.IsVisible() || !s.tools.menu.IsVisible() ||
		s.search.X()+s.search.Width() > toolbar.Width() || s.tools.menu.X()+s.tools.menu.Width() > toolbar.Width() {
		t.Fatal("shortest toolbar did not keep Search and Menu in view")
	}
	s.workspace.ToolbarWidthPercent = 60
	s.Resize(1200, 780)
	events()
	s.stack.SetSizes(vertical)
	s.splitter.SetSizes(outer)
	events()
	view := s.currentView()
	s.Close()
	restored := newShell(nil, func(*qt.QUrl) bool { return false })
	defer restored.Delete()
	restored.showLibrary(store.Library{View: view})
	if restored.IsVisible() || !restored.signIn.demo.IsVisible() || len(restored.items) != 0 {
		t.Fatal("first launch should offer sign-in and demo with no library open")
	}
	restored.signIn.demo.Click()
	if !restored.IsVisible() || restored.signIn.IsVisible() || restored.session != nil || len(restored.items) != 8 {
		t.Fatal("explicit demo did not open the offline sample library")
	}
	events()
	if restored.workspace.Layout != stacked || !slices.Equal(restored.splitter.Sizes(), outer) || !slices.Equal(restored.stack.Sizes(), vertical) ||
		!restored.workspace.CompactToolbar || restored.workspace.ToolbarWidthPercent != 60 || restored.tools.library.IsVisible() ||
		restored.read.IsVisible() || !slices.Equal(restored.toolbarChoices(restored.workspace), custom) {
		t.Fatalf("workspace restart: got %v %v want %v %v", restored.splitter.Sizes(), restored.stack.Sizes(), outer, vertical)
	}
	reset := restored.layoutMenu.Actions()
	reset[len(reset)-1].Trigger()
	events()
	if slices.Equal(restored.stack.Sizes(), vertical) || restored.workspace.Layout != stacked {
		t.Fatal("reset pane sizes did not reset the current layout")
	}
	restored.layouts[columns].Trigger()
	events()
	if !slices.Equal(restored.splitter.Sizes(), original) {
		t.Fatal("restart lost inactive pane sizes")
	}
	restored.restoreWorkspace(store.View{Splitter: legacy, Workspace: store.Workspace{Layout: "obsolete"}})
	events()
	if !restored.read.IsVisible() || !slices.Equal(restored.splitter.Sizes(), original) || restored.workspace.Layout != columns {
		t.Fatal("legacy layout failed to restore with default commands")
	}
	reset[len(reset)-1].Trigger()
	events()
	if !slices.Equal(restored.splitter.Sizes(), defaults) {
		t.Fatalf("reset columns got %v, want %v", restored.splitter.Sizes(), defaults)
	}
	restored.Close()
}

func checkWindowControls(t *testing.T) {
	t.Helper()
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	defer s.applyAppearance(defaultAppearance())
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()

	bar := s.tools.bar
	doubleClick := func(x, y int, button qt.MouseButton) {
		point := qt.NewQPointF3(float64(x), float64(y))
		defer point.Delete()
		event := qt.NewQMouseEvent(qt.QEvent__MouseButtonDblClick, point, button, button, qt.NoModifier)
		defer event.Delete()
		qt.QCoreApplication_SendEvent(bar.QObject, event.QEvent)
		events()
	}
	blank := func() int {
		for x := bar.Width() / 2; x < bar.Width()-8; x++ {
			if bar.ChildAt(x, bar.Height()/2) == nil {
				return x
			}
		}
		t.Fatal("toolbar has no blank area for a double-click")
		return 0
	}
	width, height := s.Width(), s.Height()
	doubleClick(s.search.X()+s.search.Width()/2, bar.Height()/2, qt.LeftButton)
	doubleClick(blank(), bar.Height()/2, qt.RightButton)
	if s.IsMaximized() {
		t.Fatal("toolbar double-click outside the blank left-button area maximized the window")
	}
	doubleClick(blank(), bar.Height()/2, qt.LeftButton)
	if !s.IsMaximized() {
		t.Fatal("double-clicking blank toolbar space did not maximize")
	}
	doubleClick(blank(), bar.Height()/2, qt.LeftButton)
	if s.IsMaximized() || s.Width() != width || s.Height() != height {
		t.Fatalf("toolbar did not restore the window to %dx%d (got %dx%d)", width, height, s.Width(), s.Height())
	}

	a := s.appearance
	a.InterfaceSize = interfaceSizeMax
	s.applyAppearance(a)
	for _, layout := range workspaceLayouts {
		s.layouts[layout.key].Trigger()
		s.Resize(500, 350)
		events()
		if s.Width() != 500 || s.compactPage == compactOff {
			t.Fatalf("%s clamped a 500px resize to %dpx with larger interface text", layout.key, s.Width())
		}
		s.Resize(width, height)
		events()
		if s.compactPage != compactOff || s.workspace.Layout != layout.key {
			t.Fatalf("widening the window did not restore %s", layout.key)
		}
	}
	s.Close()
}

func checkStackedCompactWidth(t *testing.T) {
	t.Helper()
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	font := qt.NewQFont5(s.Font())
	defer font.Delete()
	font.SetPixelSize(40)
	s.SetFont(font)
	events := qt.QCoreApplication_ProcessEvents
	events()

	// This width fits the vertical stack but cannot fit all three panes side by side.
	width := max(800, s.libraryPane.MinimumWidth()+max(s.listPane.MinimumWidth(), s.readerWidget.MinimumWidth())+s.splitter.HandleWidth())
	s.layouts[stacked].Trigger()
	s.Resize(width, s.Height())
	events()
	if s.compactPage != compactOff || !s.libraryPane.IsVisible() || !s.listPane.IsVisible() || !s.readerWidget.IsVisible() {
		t.Fatalf("stacked workspace compacted at %dpx with room for all panes", width)
	}
	s.layouts[columns].Trigger()
	events()
	if s.Width() != width || s.compactPage == compactOff {
		t.Fatalf("three columns did not enter compact mode at the same %dpx width", width)
	}
	s.layouts[stacked].Trigger()
	events()
	if s.Width() != width || s.compactPage != compactOff || !s.libraryPane.IsVisible() || !s.readerWidget.IsVisible() {
		t.Fatalf("stacked workspace did not return to expanded mode at %dpx", width)
	}
	s.Close()
}

func checkWindowFit(t *testing.T) {
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	screen := s.Screen().AvailableSize()
	s.fitWorkspace()
	s.showLibrary(store.Library{})
	s.signIn.demo.Click()
	qt.QCoreApplication_ProcessEvents()
	if s.Width() > screen.Width() || s.Height() > screen.Height() {
		t.Fatalf("first launch at %dx%d exceeded the %dx%d desktop", s.Width(), s.Height(), screen.Width(), screen.Height())
	}
	s.Resize(640, 420)
	qt.QCoreApplication_ProcessEvents()
	if s.Width() > 640 || !s.tools.menu.IsVisible() || !s.search.IsVisible() {
		t.Fatal("narrow window must fit the timeline toolbar")
	}
	s.Resize(1200, 780)
	s.showSettings()
	qt.QCoreApplication_ProcessEvents()
	d := qt.QApplication_ActiveModalWidget()
	if d == nil || d.Width() > screen.Width() || d.Height() > screen.Height() {
		t.Fatal("Settings exceeded the available desktop")
	}
	d.Close()
	s.Close()
}

func checkPaneReflow(t *testing.T) {
	body := strings.Repeat("<p>A long paragraph that wraps differently when the library or the timeline is hidden.</p>", 120)
	s := newShell([]article{{id: "long", name: "Long story", html: body}}, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Resize(838, 560)
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	bar := s.view.VerticalScrollBar()
	bar.SetValue(s.articleRange() / 2)
	check := func(action string) {
		t.Helper()
		events()
		middle := s.articleRange() / 2
		if middle <= 0 || bar.Value() < middle-2 || bar.Value() > middle+2 {
			t.Fatalf("%s moved the reader to %d, want near %d", action, bar.Value(), middle)
		}
	}
	s.showLibraryAction.Trigger()
	check("hide library")
	s.showLibraryAction.Trigger()
	check("restore library")
	s.focusAction.Trigger()
	check("reading mode")
	s.focusAction.Trigger()
	check("restore timeline")
	s.zoom(1)
	check("zoom")
	s.Close()
}

func checkCompactToolbarWidth(t *testing.T) {
	t.Helper()
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Resize(1200, 780)
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()

	s.workspace.ToolbarWidthPercent = minToolbarWidthPercent
	s.fitToolbar()
	events()
	s.Resize(610, 700)
	events()

	for _, page := range []compactPage{compactTimeline, compactLibrary, compactReader} {
		s.showCompactPage(page)
		events()
		bar := s.tools.bar
		if s.compactPage != page || bar.Width() >= s.Width() ||
			!s.tools.compactNav.IsVisible() || !s.tools.menu.IsVisible() ||
			s.search.IsVisible() != (page == compactTimeline) {
			t.Fatalf("compact toolbar page %d/%d at %d/%dpx: navigation visible=%v, search visible=%v, menu visible=%v",
				page, s.compactPage, bar.Width(), s.Width(), s.tools.compactNav.IsVisible(), s.search.IsVisible(), s.tools.menu.IsVisible())
		}
		for _, action := range []*qt.QAction{s.tools.compactNavSlot, s.tools.menuSlot} {
			bounds := bar.ActionGeometry(action)
			if bounds.Width() == 0 || bounds.Right() >= bar.Width() {
				t.Fatalf("compact toolbar clipped a required control on page %d", page)
			}
		}
	}

	s.workspace.ToolbarWidthPercent = 100
	s.fitToolbar()
	events()
	if s.tools.bar.Width() != s.Width() {
		t.Fatal("restoring full-width toolbar left its old maximum")
	}
}
