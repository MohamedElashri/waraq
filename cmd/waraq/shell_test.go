package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	qt "github.com/mappu/miqt/qt6"
)

func TestToday(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 10, 0, 0, time.FixedZone("local", 3600))
	if !sameDay(now.Add(-10*time.Minute).UTC(), now) || sameDay(now.Add(-11*time.Minute), now) || sameDay(now.AddDate(-1, 0, 0), now) {
		t.Fatal("Today must use the local calendar day, including the year")
	}
}

// Run on the same thread and QApplication as the widget checks.
func checkShell(t *testing.T) {
	var opened []string
	items := sampleLibrary()
	now := time.Now()
	for i := range items {
		items[i].published = now.AddDate(0, 0, -i/3)
	}
	s := newShell(items, func(link *qt.QUrl) bool {
		opened = append(opened, link.ToString())
		return true
	})
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()

	key := func(widget *qt.QWidget, k qt.Key) {
		e := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(k), qt.NoModifier)
		defer e.Delete()
		qt.QCoreApplication_SendEvent(widget.QObject, e.QEvent)
		events()
	}
	scope := func(name string) {
		t.Helper()
		for _, f := range s.filters {
			if f.node.Text(0) == name {
				s.tree.SetCurrentItem(f.node)
				events()
				return
			}
		}
		t.Fatalf("no filter %q", name)
	}
	visible := func(want ...string) {
		t.Helper()
		var got []string
		for i, a := range s.items {
			if !s.list.Item(i).IsHidden() {
				got = append(got, a.id)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("visible articles %v, want %v", got, want)
		}
	}

	if s.syncButton.IsVisible() || s.previous.IsEnabled() || !s.next.IsEnabled() {
		t.Fatalf("wrong toolbar actions for the first offline preview: sync visible=%v previous enabled=%v next enabled=%v actions=%v,%v", s.syncButton.IsVisible(), s.previous.IsEnabled(), s.next.IsEnabled(), s.previous.DefaultAction().IsEnabled(), s.next.DefaultAction().IsEnabled())
	}
	s.tree.SetFocus()
	for _, want := range []*qt.QWidget{s.search.QWidget, s.list.QWidget, s.view.QWidget} {
		key(qt.QApplication_FocusWidget(), qt.Key_Tab)
		if !want.HasFocus() {
			t.Fatalf("unexpected tab order, expected %q", want.AccessibleName())
		}
	}
	s.list.SetFocus()
	before := s.splitter.Sizes()
	s.splitter.SetSizes([]int{240, 300, 650})
	events()
	if len(before) != 3 || slices.Equal(before, s.splitter.Sizes()) {
		t.Fatal("reader panes cannot be resized")
	}
	if s.current == nil || s.current.read {
		t.Fatal("initial preview marked read")
	}
	scope("Today")
	visible("offline", "lake", "paging")
	scope("All articles")
	key(s.list.QWidget, qt.Key_O)
	if !slices.Equal(opened, []string{apiGuide}) {
		t.Fatal("original link was not opened")
	}
	key(s.list.QWidget, qt.Key_J)
	if s.current.id != "lake" || s.current.read || s.currentVisit() == nil || s.original.IsEnabled() || !s.previous.IsEnabled() {
		t.Fatal("J should open the article without marking it read yet")
	}
	scroll := s.view.VerticalScrollBar()
	widths := s.splitter.Sizes()
	scroll.SetValue(240)
	key(s.list.QWidget, qt.Key_F11)
	if s.libraryPane.IsVisible() || s.listPane.IsVisible() || !s.view.HasFocus() || s.current.id != "lake" || scroll.Value() == 0 {
		t.Fatal("reading mode lost position or did not focus the article")
	}
	key(s.view.QWidget, qt.Key_Escape)
	if !s.list.HasFocus() || !slices.Equal(s.splitter.Sizes(), widths) || s.current.id != "lake" || scroll.Value() == 0 {
		t.Fatalf("exiting reading mode lost layout or article: %v, want %v", s.splitter.Sizes(), widths)
	}
	key(s.list.QWidget, qt.Key_F9)
	if s.libraryPane.IsVisible() || !s.listPane.IsVisible() {
		t.Fatal("F9 should only hide the library")
	}
	key(s.list.QWidget, qt.Key_F9)
	// Leave enough rows below the viewport to scroll a full row plus 17 px, even with small fonts.
	s.Resize(950, min(520, 6*s.rowHeight()))
	events()
	listScroll := s.list.VerticalScrollBar()
	listScroll.SetValue(listScroll.Value() + s.timelineArticleTop(s.list.Item(1)) + 17)
	events()
	if top := s.list.ItemAt2(0, 0); top == nil || s.list.Row(top) != 1 || s.timelineArticleTop(top) != -17 {
		t.Fatalf("expected a partially visible first article before refresh, row height %d, viewport %d, scroll %d of %d, article top %d", s.rowHeight(), s.list.Viewport().Height(), listScroll.Value(), listScroll.Maximum(), s.timelineArticleTop(s.list.Item(1)))
	}
	scroll.SetValue(240)
	s.refresh.Click()
	events()
	if s.items[0].id != "arrival" || s.list.CurrentRow() != 2 || s.current.id != "lake" || scroll.Value() != 240 {
		t.Fatalf("refresh lost selection or scroll: row %d, scroll %d", s.list.CurrentRow(), scroll.Value())
	}

	if top := s.list.ItemAt2(0, 0); top == nil || s.list.Row(top) != 2 || s.timelineArticleTop(top) != -17 {
		t.Fatal("refresh moved the partially visible article")
	}
	height := s.view.Document().Size().Height()
	s.larger.Click()
	events()
	if s.view.Document().Size().Height() <= height || scroll.Value() == 0 {
		t.Fatal("font change did not resize the article in place")
	}
	s.smaller.Click()
	key(s.view.QWidget, qt.Key_M)
	key(s.view.QWidget, qt.Key_M)
	scope("Outdoors")
	visible("arrival", "lake", "ferry", "pier")
	scope("Field Notes")
	visible("arrival", "lake", "pier")
	s.search.SetText("CHALK")
	visible("lake")
	if s.current.read {
		t.Fatal("filtering marked article read")
	}
	s.search.SetText("does not exist")
	visible()
	if !s.empty.IsVisible() || s.list.IsVisible() || s.next.IsEnabled() || s.previous.IsEnabled() || s.current != nil || s.view.ToPlainText() != "" || s.star.IsEnabled() || s.read.IsEnabled() || s.original.IsEnabled() {
		t.Fatal("empty results kept stale actions")
	}
	s.search.Clear()
	scope("Unread")
	visible("arrival", "offline", "lake", "paging", "ferry", "html")
	s.list.ItemClicked(s.list.Item(2))
	events()
	visible("arrival", "offline", "lake", "paging", "ferry", "html")
	if s.list.CurrentRow() != 2 || s.total.Text() != "6 unread" || s.current.id != "lake" || s.current.read || !strings.Contains(s.view.ToPlainText(), "Listening to the lake") {
		t.Fatal("the open article should stay selected and counted as unread")
	}
	key(s.list.QWidget, qt.Key_Down)
	visible("arrival", "offline", "paging", "ferry", "html")
	if s.current.id != "paging" || s.current.read || !s.items[2].read || s.total.Text() != "5 unread" || s.list.CurrentRow() != 3 {
		t.Fatal("Down skipped the next unread article")
	}
	s.Resize(850, 590)
	events()
	checkOriginal := func() {
		t.Helper()
		need := s.original.FontMetrics().HorizontalAdvance("Open original") + 16
		if s.original.ToolButtonStyle() == qt.ToolButtonIconOnly {
			need = max(2*s.FontMetrics().Height(), s.original.IconSize().Width())
			if s.original.Icon().IsNull() || s.original.AccessibleName() != "Open Original" || !strings.Contains(s.original.ToolTip(), "(O)") {
				t.Fatal("missing Open Original icon, accessible name or shortcut hint")
			}
		}
		if !s.original.IsVisible() || s.original.Width() < need {
			t.Errorf("Open original is clipped in a narrow pane: visible=%v width=%d, need %d", s.original.IsVisible(), s.original.Width(), need)
		}
	}
	checkOriginal()
	// A customized adaptive toolbar retains the full label.
	custom := slices.Clone(s.tools.defaults)
	custom[0].hidden = true
	s.applyToolbar(custom, false)
	events()
	checkOriginal()
	if s.original.ToolButtonStyle() == qt.ToolButtonIconOnly {
		t.Fatal("custom toolbar lost its Open Original label")
	}
	s.applyToolbar(s.tools.defaults, false)
	events()
	scope("Starred")
	visible("paging", "type")
	key(s.list.QWidget, qt.Key_S)
	visible("type")
	if s.current.id != "paging" || s.current.starred {
		t.Fatal("unstarring lost the open article")
	}
	scope("All articles")
	key(s.list.QWidget, qt.Key_S)
	scope("Starred")
	visible("paging", "type")
	scope("All articles")
	s.search.SetText("البحيرة")
	visible("arabic")
	if len(opened) != 1 {
		t.Fatal("unexpected external action")
	}
}

// Uses TestReader's offscreen QApplication and its private clipboard.
func checkMenus(t *testing.T) {
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { t.Fatal("menu opened a link without an explicit request"); return false })
	defer s.Delete()
	// Leave room between the button and the screen edge so clipping can't
	// disguise a popup anchored to the wrong side of the button.
	screen := s.Screen().AvailableGeometry()
	s.Resize(min(610, screen.Width()-50), min(520, screen.Height()-24))
	s.fitWorkspace()
	s.Move(screen.Left()+38, screen.Top()+12)
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	press := func(key qt.Key, modifiers qt.KeyboardModifier, text string) {
		t.Helper()
		target := qt.QApplication_FocusWidget()
		if target == nil {
			t.Fatal("missing shortcut target")
		}
		e := qt.NewQKeyEvent3(qt.QEvent__KeyPress, int(key), modifiers, text)
		defer e.Delete()
		qt.QCoreApplication_SendEvent(target.QObject, e.QEvent)
		events()
	}
	button := s.tools.menu
	checkAnchor := func(method string) {
		t.Helper()
		corner := button.MapToGlobalWithQPoint(button.Rect().BottomRight())
		popup := s.menu.FrameGeometry()
		if !s.menu.IsVisible() || popup.Right() != corner.X() || popup.Top() != corner.Y()+1 {
			t.Errorf("%s menu top right (%d,%d), want (%d,%d) below button", method, popup.Right(), popup.Top(), corner.X(), corner.Y()+1)
		}
	}
	press(qt.Key_F10, qt.NoModifier, "")
	if !s.menu.IsVisible() {
		t.Fatal("F10 did not show application menu")
	}
	checkAnchor("F10")
	var menuOrder []string
	for _, action := range s.menu.Actions() {
		if action.IsSeparator() {
			menuOrder = append(menuOrder, "|")
		} else {
			menuOrder = append(menuOrder, action.Text())
		}
	}
	if want := []string{
		"Find Articles", "Find in Article", "Search Options", "Navigate", "|",
		"Article", "Selection", "View", "|",
		"Account", "Settings...", "Keyboard Shortcuts", "|",
		"Check for Updates...", "About Waraq", "Quit",
	}; !slices.Equal(menuOrder, want) {
		t.Fatalf("menu order = %q, want %q", menuOrder, want)
	}
	if s.syncButton.DefaultAction().IsEnabled() || !s.refresh.DefaultAction().IsEnabled() {
		t.Fatal("wrong connection actions in sample mode")
	}
	s.menu.Close()
	events()
	// Native tool button menus may run a nested event loop during Click.
	dismiss := qt.NewQTimer2(s.QObject)
	dismiss.SetSingleShot(true)
	dismiss.OnTimeout(func() { s.menu.Close() })
	dismiss.Start(0)
	button.Click()
	dismiss.Stop()
	events()
	checkAnchor("click")
	s.menu.Close()
	events()
	if s.menu.IsVisible() || button.IsDown() {
		t.Fatal("application menu did not dismiss cleanly")
	}
	press(qt.Key_F1, qt.NoModifier, "")
	dialog := qt.QApplication_ActiveModalWidget()
	if dialog == nil || dialog.WindowTitle() != "Keyboard Shortcuts" {
		t.Fatal("F1 did not open shortcut help")
	}
	dialog.Resize(580, 320)
	events()
	focus := dialog.FocusWidget()
	if focus == nil || !focus.Inherits("QScrollArea") {
		t.Fatal("shortcut help must support keyboard scrolling on short displays")
	}
	scroll := qt.UnsafeNewQScrollArea(focus.UnsafePointer())
	press(qt.Key_PageDown, qt.NoModifier, "")
	if dialog.Height() > 320 || scroll.VerticalScrollBar().Value() == 0 {
		t.Fatal("shortcuts do not fit or scroll on a short display")
	}
	press(qt.Key_Tab, qt.NoModifier, "")
	closeButton := dialog.FocusWidget()
	if closeButton == nil || !closeButton.Inherits("QPushButton") || !closeButton.IsVisible() ||
		!dialog.Rect().ContainsWithQPoint(closeButton.MapTo2(dialog, closeButton.Rect().BottomRight())) {
		t.Fatal("Close is not accessible below the shortcuts")
	}
	dialog.Close()
	events()
	s.ActivateWindow()
	s.list.SetFocus()
	events()
	press(qt.Key_Comma, qt.ControlModifier, ",")
	if dialog := qt.QApplication_ActiveModalWidget(); dialog == nil || dialog.WindowTitle() != "Settings" {
		t.Fatal("Ctrl+, did not open Settings")
	}
	press(qt.Key_End, qt.NoModifier, "")
	press(qt.Key_Home, qt.NoModifier, "")
	press(qt.Key_Tab, qt.NoModifier, "")
	if qt.QApplication_FocusWidget().AccessibleName() != "App theme" {
		t.Fatal("Tab should move from the categories to the selected page")
	}
	press(qt.Key_End, qt.NoModifier, "")
	press(qt.Key_Escape, qt.NoModifier, "")
	if qt.QApplication_ActiveModalWidget() != nil || s.appearance != defaultAppearance() || s.current.read {
		t.Fatal("canceling the settings preview changed the reader")
	}
	s.ActivateWindow()
	s.list.SetFocus()
	events()
	press(qt.Key_Equal, qt.ControlModifier, "=")
	if s.appearance.FontSize != 14 {
		t.Fatal("Ctrl+= did not increase text size")
	}
	press(qt.Key_0, qt.ControlModifier, "0")
	if s.appearance.FontSize != 13 {
		t.Fatal("Ctrl+0 did not reset text size")
	}
	press(qt.Key_C, qt.ControlModifier|qt.ShiftModifier, "")
	if qt.QGuiApplication_Clipboard().Text() != apiGuide || s.current.read {
		t.Fatal("copy article link changed read state or copied wrong URL")
	}
	press(qt.Key_F10, qt.ShiftModifier, "")
	if !s.articleMenu.IsVisible() || s.current.read || !s.copyLink.IsEnabled() {
		t.Fatal("keyboard menu did not target current preview")
	}
	s.articleMenu.Close()
	events()

	press(qt.Key_F11, qt.NoModifier, "")
	press(qt.Key_F10, qt.ShiftModifier, "")
	popup := qt.QApplication_ActivePopupWidget()
	if popup == nil || !popup.Inherits("QMenu") || s.current.read ||
		!slices.ContainsFunc(popup.Actions(), func(a *qt.QAction) bool { return a.Text() == "Copy Article Link" }) {
		t.Fatal("Shift+F10 did not show reader actions for the preview")
	}
	escape := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(qt.Key_Escape), qt.ShiftModifier)
	defer escape.Delete()
	qt.QCoreApplication_SendEvent(popup.QObject, escape.QEvent)
	events()
	if qt.QApplication_ActivePopupWidget() != nil || !s.focusAction.IsChecked() {
		t.Fatal("Escape with a retained Shift modifier should dismiss only the reader menu")
	}
	press(qt.Key_Escape, qt.NoModifier, "")

	s.tree.SetCurrentItem(s.filters[2].node)
	s.selectRow(0)
	events()
	if s.list.Item(0).IsHidden() || s.items[0].read {
		t.Fatal("opening an unread article should keep its row visible")
	}
	pos := s.list.VisualItemRect(s.list.Item(1)).Center()
	viewport := s.list.Viewport()
	context := qt.NewQContextMenuEvent(qt.QContextMenuEvent__Mouse, pos, viewport.MapToGlobalWithQPoint(pos))
	defer context.Delete()
	qt.QCoreApplication_SendEvent(viewport.QObject, context.QEvent)
	events()
	if !s.list.Item(0).IsHidden() || s.list.CurrentRow() != 1 {
		t.Fatal("context preview kept the previous read row in Unread")
	}
	if !s.articleMenu.IsVisible() || s.current.id != "lake" || s.current.read || s.copyLink.IsEnabled() || s.original.IsEnabled() {
		t.Fatal("context menu must preview target and disable unavailable links")
	}
	for _, action := range s.articleMenu.Actions() {
		if action.Text() == "Star" {
			action.Trigger()
			break
		}
	}
	s.articleMenu.Close()
	events()
	if !s.current.starred || !s.star.IsChecked() || s.current.read || s.items[0].starred {
		t.Fatal("context star did not match toolbar and preview")
	}
	s.search.SetFocus()
	press(qt.Key_S, qt.NoModifier, "s")
	if s.search.Text() != "s" || !s.items[1].starred {
		t.Fatal("article shortcut consumed search text")
	}
	s.Close()
}

func checkTimeline(t *testing.T) {
	items := sampleLibrary()
	// Place a read item, a non-matching item and a different folder between hits.
	items[0].text += " probe"
	items[6].text += " probe"
	items[2].read = true
	s := newShell(items, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	press := func(key qt.Key) {
		t.Helper()
		target := qt.QApplication_FocusWidget()
		if target == nil {
			t.Fatal("missing focus before navigation")
		}
		e := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(key), qt.NoModifier)
		defer e.Delete()
		qt.QCoreApplication_SendEvent(target.QObject, e.QEvent)
		events()
	}
	node := func(key string) *qt.QTreeWidgetItem {
		t.Helper()
		for _, f := range s.filters {
			if f.key == key {
				return f.node
			}
		}
		t.Fatalf("no filter %q", key)
		return nil
	}
	s.tree.SetFocus()
	press(qt.Key_Right)
	if !s.list.HasFocus() {
		t.Fatal("Right did not focus the timeline")
	}
	press(qt.Key_Right)
	if !s.view.HasFocus() || s.current.read {
		t.Fatal("moving to the reader should leave the preview unread")
	}
	press(qt.Key_Left)
	press(qt.Key_Left)
	if !s.tree.HasFocus() {
		t.Fatal("Left did not return to the subscriptions")
	}

	s.tree.SetCurrentItem(node("folder:Technology"))
	s.search.SetText("probe")
	s.list.SetFocus()
	press(qt.Key_N)
	if s.current.id != "html" || s.current.read || s.items[0].read || s.items[1].read || s.total.Text() != "2 results" {
		t.Fatal("Next Unread crossed a filter or marked the preview read")
	}
	press(qt.Key_N)
	if s.current.id != "offline" || s.current.read || !s.items[6].read || s.nextUnread.IsEnabled() {
		t.Fatal("Next Unread should wrap to the earlier match and stop")
	}
	press(qt.Key_N)
	if s.current.id != "offline" || s.items[1].read {
		t.Fatal("exhausted search moved into another feed")
	}
	s.search.Clear()
	s.tree.SetCurrentItem(node("folder:Outdoors"))
	s.unreadOnly.Click()
	events()
	if s.current.id != "lake" || s.current.read || !s.list.Item(7).IsHidden() || !s.unreadOnly.IsChecked() {
		t.Fatal("unread filter should preview the long article and hide read rows")
	}
	press(qt.Key_Space)
	scroll := s.view.VerticalScrollBar()
	if scroll.Value() == 0 || s.current.id != "lake" || s.current.read {
		t.Fatal("Space failed to page the preview")
	}
	s.view.SetFocus()
	scroll.SetValue(scroll.Maximum())
	press(qt.Key_Space)
	if s.current.id != "ferry" || s.current.read || s.list.Item(4).IsHidden() || s.list.CurrentRow() != 4 {
		t.Fatal("Space did not open the next unread at the end of the document")
	}
	press(qt.Key_N)
	if s.current.id != "lake" || s.current.read || !s.items[4].read || s.nextUnread.IsEnabled() || s.empty.IsVisible() ||
		s.list.CurrentRow() != 1 || !s.list.Item(4).IsHidden() || s.total.Text() != "1 unread" {
		t.Fatal("only the final open row should remain after exhausting unread articles")
	}
	s.read.Click()
	if s.total.Text() != "All read" || s.list.Item(1).IsHidden() || !s.current.read {
		t.Fatal("manual read should keep the selected article until navigation")
	}
	s.hideReadFeeds.SetChecked(true)
	if node("folder:Outdoors").IsHidden() || !node("feed:Field Notes").IsHidden() {
		t.Fatal("hide read feeds lost the selected folder or kept its read feed")
	}
	s.tree.SetCurrentItem(node("all"))
	if !node("folder:Outdoors").IsHidden() || s.unreadOnly.IsChecked() {
		t.Fatal("changing view did not release the empty folder and timeline filter")
	}
	s.hideReadFeeds.SetChecked(false)
	if node("feed:Field Notes").IsHidden() {
		t.Fatal("unhiding read feeds did not restore subscriptions")
	}
	s.Close()
}

func checkPreview(t *testing.T) {
	s := newShell([]article{{id: "hidden", name: "Other"}, {id: "only", name: "Long article", html: strings.Repeat("<p>Read on</p>", 80)}}, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	s.search.SetText("Long article")
	qt.QCoreApplication_ProcessEvents()
	if s.list.CurrentRow() != 1 {
		t.Fatal("preview not selected after filtering")
	}
	bar := s.view.VerticalScrollBar()
	bar.SetValue(bar.Maximum())
	end := bar.Maximum()
	s.pageOrAdvance()
	qt.QCoreApplication_ProcessEvents()
	if !s.preview.IsVisible() || s.current.read || end == 0 || bar.Value() != end || bar.Maximum() != end || s.StatusBar().IsVisible() {
		t.Fatal("completion changed a preview or moved its last line")
	}
	s.list.SetCurrentRow2(0, qt.QItemSelectionModel__NoUpdate)
	s.preview.Click()
	if s.current.read || s.currentVisit() == nil || s.preview.IsVisible() {
		t.Fatal("open preview did not open the article")
	}
	s.Close()
}

func checkFeedNavigation(t *testing.T) {
	s := newShell([]article{
		{id: "a", feed: "First", name: "Match"},
		{id: "b", feed: "Middle", name: "Other"},
		{id: "read", feed: "Last", name: "Match", read: true},
		{id: "c", feed: "Last", name: "Match"},
	}, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	s.search.SetText("match")
	s.goFeed.Trigger()
	if s.filters[s.active].key != "feed:First" || s.current.read {
		t.Fatal("go to feed opened or lost the article")
	}
	s.stepFeed(1)
	if s.current.id != "c" || s.current.read || s.search.Text() != "match" {
		t.Fatal("unread feed ignored the query or marked its preview read")
	}
	s.stepFeed(-1)
	if s.current.id != "a" || s.current.read {
		t.Fatal("previous unread feed failed")
	}
	s.stepFeed(-1)
	if s.current.id != "c" {
		t.Fatal("previous unread feed did not wrap")
	}
	s.goToScope("all")
	s.selectRow(0)
	s.stepFeed(1)
	if !s.items[0].read || s.current.id != "c" || s.current.read {
		t.Fatal("next unread feed targeted the article being left")
	}
	s.Close()
}
