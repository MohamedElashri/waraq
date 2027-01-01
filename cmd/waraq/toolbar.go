package main

import (
	"runtime"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

type toolbarItem struct {
	id, label, group string
	button           *qt.QToolButton
}

// Keep the widget actions separate from the shared command actions. Hiding
// a toolbar button must leave its menu entries and shortcuts enabled.
type toolbarSlot struct {
	toolbarItem
	separator, widget *qt.QAction
}

type toolbarControls struct {
	bar                         *qt.QToolBar
	menu, options               *qt.QToolButton
	library, share              *qt.QAction
	compactNav                  *qt.QToolButton
	compactNavSlot              *qt.QAction
	connect, offline, configure *qt.QAction
	header                      *qt.QWidget
	search, menuSlot            *qt.QAction
	timelineGap, readerGap      *qt.QWidget
	timelineStart, readerStart  *qt.QAction
	aligned, paneAligned        bool
	slots                       map[string]toolbarSlot
	defaults                    []toolbarChoice
	originalWidth               int
}

func (s *shell) setupToolbar(bar *qt.QToolBar, menu *qt.QToolButton, items []toolbarItem) {
	t := &s.tools
	t.bar, t.menu = bar, menu
	pad := max(1, bar.FontMetrics().Height()/12)
	bar.Layout().SetContentsMargins(4*pad, pad, 4*pad, pad)
	// Carry the pane backgrounds through the toolbar without changing
	// native button rendering, focus indicators or window decorations.
	bar.OnPaintEvent(func(_ func(*qt.QPaintEvent), _ *qt.QPaintEvent) {
		p := qt.NewQPainter2(bar.QPaintDevice)
		defer p.Delete()
		palette := bar.Palette()
		defer runtime.KeepAlive(palette)
		p.FillRect2(0, 0, bar.Width(), bar.Height(), palette.Window())
		if t.paneAligned {
			timeline := s.listPane.Palette()
			defer runtime.KeepAlive(timeline)
			p.FillRect2(s.listPane.X(), 0, s.listPane.Width(), bar.Height(), timeline.Base())
			p.FillRect2(s.readerWidget.X(), 0, s.readerWidget.Width(), bar.Height(), palette.Base())
		}
		p.End()
	})
	t.originalWidth = s.original.MinimumWidth()
	t.slots = make(map[string]toolbarSlot)
	toggle := tool("Library", s.showLibraryAction.ToolTip(), s.showLibraryAction.Icon())
	toggle.SetDefaultAction(s.showLibraryAction)
	toggle.SetAccessibleName("Show Library")
	if !toggle.Icon().IsNull() {
		toggle.SetToolButtonStyle(qt.ToolButtonIconOnly)
	}
	t.library = bar.AddWidget(toggle.QWidget)
	t.compactNav = tool("Feeds", "Show feeds", s.showLibraryAction.Icon())
	t.compactNav.OnClicked(func() {
		if s.compactPage == compactTimeline {
			s.showCompactPage(compactLibrary)
		} else {
			s.focusAction.SetChecked(false)
			s.showCompactPage(compactTimeline)
		}
	})
	t.compactNavSlot = bar.AddWidget(t.compactNav.QWidget)
	t.connect = bar.AddWidget(s.account.QWidget)
	offline := qt.NewQLabel3("Offline")
	offline.SetMargin(s.FontMetrics().Height() / 4)
	t.offline = bar.AddWidget(offline.QWidget)
	t.timelineGap, t.readerGap = qt.NewQWidget2(), qt.NewQWidget2()
	t.timelineGap.SetFixedWidth(0)
	t.readerGap.SetFixedWidth(0)
	t.timelineStart = bar.AddWidget(t.timelineGap)
	t.readerStart = bar.AddWidget(t.readerGap)
	timer := qt.NewQTimer2(s.QObject)
	timer.SetSingleShot(true)
	timer.OnTimeout(s.fitToolbar)
	for _, item := range items {
		hidden := item.group == "size" || item.group == "history" || item.id == "previous" || item.id == "next"
		t.defaults = append(t.defaults, toolbarChoice{id: item.id, label: item.label, hidden: hidden})
		t.slots[item.id] = toolbarSlot{item, bar.AddSeparator(), bar.AddWidget(item.button.QWidget)}
		// Labels such as Reconnect and Retry have different widths.
		action := item.button.DefaultAction()
		autoName := item.button.AccessibleName() == ""
		if autoName {
			item.button.SetAccessibleName(action.Text())
		}
		last := action.IconText()
		action.OnChanged(func() {
			if autoName && item.button.AccessibleName() != action.Text() {
				item.button.SetAccessibleName(action.Text())
			}
			if text := action.IconText(); text != last {
				last = text
				timer.Start(0)
			}
		})
	}
	space := qt.NewQWidget2()
	space.SetSizePolicy2(qt.QSizePolicy__Expanding, qt.QSizePolicy__Preferred)
	for _, spacer := range []*qt.QWidget{t.timelineGap, t.readerGap, space} {
		spacer.SetAttribute(qt.WA_TransparentForMouseEvents)
	}
	s.share.SetIcon(s.symbol("document-share"))
	share := tool("Share", "Share article", s.share.Icon())
	share.SetDefaultAction(s.share.MenuAction())
	share.SetAccessibleName("Share article")
	share.SetToolTip("Share article")
	share.SetToolButtonStyle(qt.ToolButtonIconOnly)
	share.SetPopupMode(qt.QToolButton__InstantPopup)
	t.share = bar.AddWidget(share.QWidget)
	s.pictures.slot = bar.AddWidget(s.pictures.button.QWidget)
	s.pictures.slot.SetVisible(false)
	bar.AddWidget(space)
	t.search = bar.AddWidget(s.search.QWidget)
	t.menuSlot = bar.AddWidget(menu.QWidget)
	context := qt.NewQMenu(bar.QWidget)
	context.AddMenu(s.layoutMenu)
	context.AddAction(t.configure)
	bar.SetContextMenuPolicy(qt.CustomContextMenu)
	bar.OnCustomContextMenuRequested(func(pos *qt.QPoint) {
		context.Popup(bar.MapToGlobalWithQPoint(pos))
	})
	bar.OnMouseDoubleClickEvent(func(super func(*qt.QMouseEvent), e *qt.QMouseEvent) {
		if e.Button() != qt.LeftButton || s.IsFullScreen() || bar.ChildAt(e.X(), e.Y()) != nil {
			super(e)
			return
		}
		e.Accept()
		if s.IsMaximized() {
			s.ShowNormal()
		} else {
			s.ShowMaximized()
		}
	})
	s.applyToolbar(t.defaults, false)
	s.readerWidget.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		if e.Size().Width() != e.OldSize().Width() {
			timer.Start(0)
		}
	})
	s.splitter.OnSplitterMoved(func(_, _ int) { s.fitToolbar() })
	s.OnShowEvent(func(super func(*qt.QShowEvent), e *qt.QShowEvent) {
		super(e)
		s.updateCompactLayout(s.Width())
		s.fitToolbar()
	})
	s.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		if e.Size().Width() != e.OldSize().Width() {
			s.updateCompactLayout(s.Width())
			timer.Start(0)
		}
	})
}

// Ignore obsolete and duplicate IDs, then append newly introduced commands.
func (s *shell) toolbarChoices(w store.Workspace) []toolbarChoice {
	// Older versions saved untouched defaults. Only upgrade unmarked
	// settings so users can explicitly recreate that exact arrangement.
	const previous = "sync refresh back forward previous next unread read star reader original smaller size larger mode"
	if !w.ToolbarMigrated && !w.CompactToolbar && len(w.HiddenTools) == 0 && slices.Equal(w.ToolbarOrder, strings.Fields(previous)) {
		return slices.Clone(s.tools.defaults)
	}
	choices := make([]toolbarChoice, 0, len(s.tools.defaults))
	seen := make(map[string]bool)
	for _, id := range w.ToolbarOrder {
		if slot, ok := s.tools.slots[id]; ok && !seen[id] {
			choices = append(choices, toolbarChoice{id, slot.label, slices.Contains(w.HiddenTools, id)})
			seen[id] = true
		}
	}
	for _, choice := range s.tools.defaults {
		if !seen[choice.id] {
			choices = append(choices, choice)
		}
	}
	return choices
}

func (s *shell) applyToolbar(choices []toolbarChoice, compact bool) {
	w, t := &s.workspace, &s.tools
	legacyHideSubscribe := slices.Contains(w.HiddenTools, "subscribe")
	w.ToolbarOrder, w.HiddenTools = nil, nil
	w.CompactToolbar = compact
	w.ToolbarMigrated = true
	t.aligned = slices.Equal(choices, t.defaults)
	if legacyHideSubscribe && !slices.Contains(w.HiddenToolbarControls, "subscribe") {
		hidden := w.HiddenToolbarControls
		if hidden == nil {
			// Hiding Subscribe made the old toolbar custom by default.
			hidden = []string{"library", "share"}
		}
		w.HiddenToolbarControls = append(slices.Clone(hidden), "subscribe")
	}
	s.libraryHeader.SetVisible(!slices.Contains(w.HiddenToolbarControls, "subscribe"))
	t.timelineStart.SetVisible(t.aligned)
	t.readerStart.SetVisible(t.aligned)
	var previous *qt.QWidget
	for _, choice := range choices {
		w.ToolbarOrder = append(w.ToolbarOrder, choice.id)
		if choice.hidden {
			w.HiddenTools = append(w.HiddenTools, choice.id)
		}
		slot := t.slots[choice.id]
		if t.aligned {
			switch choice.id {
			case "previous":
				t.bar.InsertAction(t.share, t.timelineStart)
				t.bar.InsertAction(t.share, t.search)
			case "read":
				t.bar.InsertAction(t.share, t.readerStart)
			}
		}
		t.bar.InsertAction(t.share, slot.separator)
		t.bar.InsertAction(t.share, slot.widget)
		if previous != nil {
			qt.QWidget_SetTabOrder(previous, slot.button.QWidget)
		}
		previous = slot.button.QWidget
	}
	if !t.aligned {
		t.bar.InsertAction(t.menuSlot, t.search)
	}
	s.paneTabOrder()
	s.fitToolbar()
}

func (s *shell) iconOnly(slot toolbarSlot, wide bool) bool {
	switch slot.id {
	case "back", "forward", "previous", "next", "smaller", "larger":
		return true
	case "read", "star", "mode", "reader", "sync":
		return s.tools.aligned || !wide
	case "unread", "original":
		return s.tools.aligned
	case "refresh":
		// Keep Reconnect and recovery commands explicit.
		return s.tools.aligned && s.session == nil
	default:
		return !wide
	}
}

func (s *shell) hiddenToolbarControls() []string {
	if s.workspace.HiddenToolbarControls == nil && !s.tools.aligned {
		// Older customized layouts showed these controls only in the default order.
		return []string{"library", "share"}
	}
	return s.workspace.HiddenToolbarControls
}

// Let Qt measure the actual theme, fonts and current command labels. Shorten
// buttons first, then leave trailing commands in the menu on narrow windows.
func (s *shell) fitToolbar() {
	t, w := &s.tools, &s.workspace
	// Hiding a QWidgetAction also disables its widget. Keep button state
	// tied to the command, even when it only appears in a menu.
	defer func() {
		layout := t.bar.Layout()
		layout.Activate()
		if s.compactPage != compactOff && t.bar.MaximumWidth() < s.Width() && t.bar.IsVisible() {
			// A toolbar can move an action to overflow even though its action
			// is visible. Check the actual geometry after the native layout.
			s.Layout().Activate()
			layout.Activate()
			missingWidth := func(action *qt.QAction, widget *qt.QWidget) int {
				if !action.IsVisible() {
					return 0
				}
				bounds := t.bar.ActionGeometry(action)
				if widget.IsVisible() && bounds.Width() > 0 && bounds.Right() < t.bar.Width() {
					return 0
				}
				return widget.SizeHint().Width() + max(0, layout.Spacing())
			}
			missing := missingWidth(t.menuSlot, t.menu.QWidget) +
				missingWidth(t.compactNavSlot, t.compactNav.QWidget) +
				missingWidth(t.search, s.search.QWidget)
			if missing > 0 {
				minimum := max(t.bar.SizeHint().Width(), t.bar.MaximumWidth()+missing)
				t.bar.SetMaximumWidth(min(s.Width(), minimum))
				s.Layout().Activate()
				layout.Activate()
			}
		}
		t.bar.WidgetForAction(t.share).SetEnabled(s.share.MenuAction().IsEnabled())
		s.account.SetEnabled(s.account.DefaultAction().IsEnabled())
		s.pictures.button.SetEnabled(s.pictures.load.IsEnabled())
		for _, slot := range t.slots {
			slot.button.SetEnabled(slot.button.DefaultAction().IsEnabled())
		}
	}()
	compact := w.CompactToolbar
	unit := s.FontMetrics().Height()
	page := s.compactPage
	t.compactNavSlot.SetVisible(page != compactOff)
	t.search.SetVisible(page == compactOff || page == compactTimeline)
	if page == compactTimeline {
		t.compactNav.SetText("Feeds")
		t.compactNav.SetToolTip("Show feeds")
		t.compactNav.SetArrowType(qt.NoArrow)
	} else if page != compactOff {
		t.compactNav.SetText("Back to Articles")
		t.compactNav.SetToolTip("Back to Articles (Esc)")
		arrow := qt.LeftArrow
		if t.bar.IsRightToLeft() {
			arrow = qt.RightArrow
		}
		t.compactNav.SetArrowType(arrow)
	}
	t.compactNav.SetAccessibleName(t.compactNav.Text())
	t.paneAligned = false
	t.timelineGap.SetFixedWidth(0)
	t.readerGap.SetFixedWidth(0)
	width := s.Width()
	searchWidth := s.search.MinimumWidth()
	if percent := toolbarWidthPercent(w.ToolbarWidthPercent); percent < 100 {
		layout := t.bar.Layout()
		margins := layout.ContentsMargins()
		spacing := layout.Spacing()
		pinned := t.menu.SizeHint().Width() + margins.Left() + margins.Right() + spacing
		if t.search.IsVisible() {
			searchWidth = max(searchWidth, s.search.MinimumSizeHint().Width())
			if t.compactNavSlot.IsVisible() {
				// Compact timelines pin a text button beside Search. Reserve
				// the preferred search width so Qt keeps Menu out of overflow.
				searchWidth = max(searchWidth, s.search.SizeHint().Width())
			}
			pinned += searchWidth + spacing
		}
		if t.compactNavSlot.IsVisible() {
			pinned += t.compactNav.SizeHint().Width() + spacing
		}
		width = min(width, max(width*percent/100, pinned))
	}
	if t.bar.MaximumWidth() != width {
		t.bar.SetMaximumWidth(width)
	}
	wide := width >= 67*unit
	t.bar.Update()
	hidden := s.hiddenToolbarControls()
	t.share.SetVisible(!slices.Contains(hidden, "share") && (page == compactOff || page == compactReader))
	t.library.SetVisible(!slices.Contains(hidden, "library") && page == compactOff && !s.focusAction.IsChecked())
	s.pictures.slot.SetVisible(s.pictures.load.IsEnabled() && !slices.Contains(hidden, "images"))
	if s.session == nil && t.aligned {
		s.account.SetToolButtonStyle(qt.ToolButtonTextOnly)
		s.account.DefaultAction().SetIconText("Connect")
	} else {
		s.account.SetToolButtonStyle(qt.ToolButtonTextBesideIcon)
		s.account.DefaultAction().SetIconText(s.account.DefaultAction().Text())
	}
	t.connect.SetVisible(s.session == nil && page != compactReader)
	t.offline.SetVisible(s.session != nil && s.session.client == nil && page != compactReader)
	previous := ""
	var shown []toolbarSlot
	for _, id := range w.ToolbarOrder {
		slot, ok := t.slots[id]
		if !ok {
			continue
		}
		b := slot.button
		visible := !slices.Contains(w.HiddenTools, id)
		if t.aligned && page != compactOff {
			switch slot.group {
			case "article", "mode", "size", "history":
				visible = visible && page == compactReader
			case "connection":
				visible = visible && page != compactReader
			case "navigation":
				visible = visible && page != compactLibrary
			}
		}
		if id == "refresh" && t.aligned && s.session != nil && s.session.client != nil && s.session.failure == nil && !s.session.historyFailed() {
			visible = false
		}
		if id == "sync" && (s.session == nil || s.session.client == nil) {
			visible = false
		}
		slot.widget.SetVisible(visible)
		slot.separator.SetVisible(!t.aligned && visible && previous != "" && previous != slot.group)
		if !visible {
			continue
		}
		previous = slot.group
		shown = append(shown, slot)
		if id == "size" {
			continue
		}
		// Keep native targets comfortably spaced even with small theme icons.
		icons := (compact || s.iconOnly(slot, wide)) && !b.Icon().IsNull()
		minimum := 2 * unit
		if id == "original" && !icons {
			minimum = max(minimum, t.originalWidth)
		}
		b.SetMinimumWidth(minimum)
		switch {
		case icons:
			b.SetToolButtonStyle(qt.ToolButtonIconOnly)
		case id == "refresh" && t.aligned && s.session != nil, !wide && id == "unread":
			b.SetToolButtonStyle(qt.ToolButtonTextOnly)
		default:
			b.SetToolButtonStyle(qt.ToolButtonTextBesideIcon)
		}
	}
	fits := func() bool {
		t.bar.Layout().Invalidate()
		need := t.bar.SizeHint().Width()
		if t.search.IsVisible() {
			need -= s.search.SizeHint().Width() - searchWidth
		}
		return need <= width
	}
	image := s.pictures.button
	image.SetToolButtonStyle(qt.ToolButtonTextBesideIcon)
	if s.pictures.slot.IsVisible() && !image.Icon().IsNull() && !fits() {
		image.SetToolButtonStyle(qt.ToolButtonIconOnly)
	}
	if fits() {
		s.alignToolbar(fits)
		return
	}
	t.share.SetVisible(false)
	if fits() {
		return
	}
	t.library.SetVisible(false)
	if fits() {
		return
	}
	for _, id := range []string{"mode", "reader", "star", "read", "sync", "refresh"} {
		b := t.slots[id].button
		if !b.Icon().IsNull() && b.ToolButtonStyle() != qt.ToolButtonIconOnly {
			b.SetToolButtonStyle(qt.ToolButtonIconOnly)
			if fits() {
				return
			}
		}
	}
	t.connect.SetVisible(false)
	for i := len(shown) - 1; i >= 0 && !fits(); i-- {
		shown[i].widget.SetVisible(false)
		shown[i].separator.SetVisible(false)
	}
	if !fits() {
		s.pictures.slot.SetVisible(false)
	}
	if !fits() {
		t.offline.SetVisible(false)
	}
}

// Let each group start over its pane when all the native controls fit.
func (s *shell) alignToolbar(fits func() bool) {
	t := &s.tools
	if !t.aligned || s.compactPage != compactOff || s.workspace.Layout != columns || !s.libraryPane.IsVisible() || t.bar.IsRightToLeft() {
		return
	}
	layout := t.bar.Layout()
	inset := s.FontMetrics().Height() / 2
	align := func(gap *qt.QWidget, first *qt.QAction, x int) bool {
		layout.Invalidate()
		layout.Activate()
		geometry := t.bar.ActionGeometry(first)
		if geometry.IsEmpty() || geometry.X() > x+inset {
			return false
		}
		gap.SetFixedWidth(x + inset - geometry.X())
		return fits()
	}
	t.paneAligned = align(t.timelineGap, t.search, s.listPane.X()) &&
		align(t.readerGap, t.slots["read"].widget, s.readerWidget.X())
	if !t.paneAligned {
		t.timelineGap.SetFixedWidth(0)
		t.readerGap.SetFixedWidth(0)
	}
}
