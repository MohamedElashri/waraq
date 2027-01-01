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
	connect, offline, configure *qt.QAction
	header, host                *qt.QWidget
	headerAction                *qt.QAction
	listLayout                  *qt.QVBoxLayout
	hostLayout                  *qt.QHBoxLayout
	aligned                     bool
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
		if t.headerAction.IsVisible() {
			p.FillRect2(0, 0, bar.Width(), bar.Height(), palette.Base())
			p.FillRect2(s.libraryPane.X(), 0, s.libraryPane.Width(), bar.Height(), palette.Window())
		} else {
			// A single background avoids splitting a button across two colors.
			p.FillRect2(0, 0, bar.Width(), bar.Height(), palette.Window())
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
	t.connect = bar.AddWidget(s.account.QWidget)
	offline := qt.NewQLabel3("Offline")
	offline.SetMargin(s.FontMetrics().Height() / 4)
	t.offline = bar.AddWidget(offline.QWidget)
	t.host = qt.NewQWidget2()
	t.hostLayout = qt.NewQHBoxLayout(t.host)
	t.hostLayout.SetSpacing(0)
	t.headerAction = bar.AddWidget(t.host)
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
	bar.AddWidget(s.search.QWidget)
	bar.AddWidget(menu.QWidget)
	context := qt.NewQMenu(bar.QWidget)
	context.AddMenu(s.layoutMenu)
	context.AddAction(t.configure)
	bar.SetContextMenuPolicy(qt.CustomContextMenu)
	bar.OnCustomContextMenuRequested(func(pos *qt.QPoint) {
		context.Popup(bar.MapToGlobalWithQPoint(pos))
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
		s.fitToolbar()
	})
	s.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		s.fitToolbar()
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
	// An existing default layout gains Subscribe beside the Library toggle.
	if slices.Equal(choices, s.tools.defaults[1:]) {
		return slices.Clone(s.tools.defaults)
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
	w.ToolbarOrder, w.HiddenTools = nil, nil
	w.CompactToolbar = compact
	w.ToolbarMigrated = true
	t.aligned = slices.Equal(choices, t.defaults)
	var previous *qt.QWidget
	for _, choice := range choices {
		w.ToolbarOrder = append(w.ToolbarOrder, choice.id)
		if choice.hidden {
			w.HiddenTools = append(w.HiddenTools, choice.id)
		}
		slot := t.slots[choice.id]
		if choice.id == "unread" {
			t.bar.InsertAction(t.share, t.headerAction)
		}
		t.bar.InsertAction(t.share, slot.separator)
		t.bar.InsertAction(t.share, slot.widget)
		if previous != nil {
			qt.QWidget_SetTabOrder(previous, slot.button.QWidget)
		}
		previous = slot.button.QWidget
	}
	s.paneTabOrder()
	s.fitToolbar()
}

func (s *shell) iconOnly(slot toolbarSlot, wide bool) bool {
	switch slot.id {
	case "subscribe", "back", "forward", "previous", "next", "smaller", "larger":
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
		t.bar.Layout().Activate()
		t.bar.WidgetForAction(t.share).SetEnabled(s.share.MenuAction().IsEnabled())
		s.account.SetEnabled(s.account.DefaultAction().IsEnabled())
		s.pictures.button.SetEnabled(s.pictures.load.IsEnabled())
		for _, slot := range t.slots {
			slot.button.SetEnabled(slot.button.DefaultAction().IsEnabled())
		}
	}()
	compact := w.CompactToolbar
	unit := s.FontMetrics().Height()
	width := s.Width()
	searchWidth := s.search.MinimumWidth()
	if percent := toolbarWidthPercent(w.ToolbarWidthPercent); percent < 100 {
		layout := t.bar.Layout()
		margins := layout.ContentsMargins()
		searchWidth = max(searchWidth, s.search.MinimumSizeHint().Width())
		pinned := searchWidth + t.menu.SizeHint().Width() + margins.Left() + margins.Right() + 2*layout.Spacing()
		width = min(width, max(width*percent/100, pinned))
	}
	if t.bar.MaximumWidth() != width {
		t.bar.SetMaximumWidth(width)
	}
	wide := width >= 67*unit
	t.bar.Update()
	hidden := s.hiddenToolbarControls()
	t.share.SetVisible(!slices.Contains(hidden, "share"))
	t.library.SetVisible(!slices.Contains(hidden, "library") && !s.focusAction.IsChecked())
	s.pictures.slot.SetVisible(s.pictures.load.IsEnabled() && !slices.Contains(hidden, "images"))
	if s.session == nil && t.aligned {
		s.account.SetToolButtonStyle(qt.ToolButtonTextOnly)
		s.account.DefaultAction().SetIconText("Connect")
	} else {
		s.account.SetToolButtonStyle(qt.ToolButtonTextBesideIcon)
		s.account.DefaultAction().SetIconText(s.account.DefaultAction().Text())
	}
	t.connect.SetVisible(s.session == nil)
	t.offline.SetVisible(s.session != nil && s.session.client == nil)
	focus := s.FocusWidget()
	if focus != nil && t.header.IsAncestorOf(focus) {
		defer func() {
			if focus.IsVisible() {
				focus.SetFocus()
			}
		}()
	}
	t.headerAction.SetVisible(false)
	previous := ""
	var shown []toolbarSlot
	for _, id := range w.ToolbarOrder {
		slot := t.slots[id]
		b := slot.button
		visible := !slices.Contains(w.HiddenTools, id)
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
		return t.bar.SizeHint().Width()-s.search.SizeHint().Width()+searchWidth <= width
	}
	image := s.pictures.button
	image.SetToolButtonStyle(qt.ToolButtonTextBesideIcon)
	if s.pictures.slot.IsVisible() && !image.Icon().IsNull() && !fits() {
		image.SetToolButtonStyle(qt.ToolButtonIconOnly)
	}
	if fits() {
		s.alignHeading(width, searchWidth)
		return
	}
	t.placeHeader(false)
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

// The same heading and filters live above the list when there isn't room
// between toolbar groups, or a custom order puts the actions elsewhere.
func (t *toolbarControls) placeHeader(inBar bool) {
	t.headerAction.SetVisible(inBar)
	if t.host.IsAncestorOf(t.header) == inBar {
		return
	}
	if inBar {
		t.hostLayout.AddWidget(t.header)
	} else {
		t.listLayout.InsertWidget(0, t.header)
	}
	t.header.Show()
}

func (s *shell) alignHeading(toolbarWidth, searchWidth int) {
	t := &s.tools
	if !t.aligned || s.workspace.Layout != columns || !s.libraryPane.IsVisible() || !s.IsVisible() {
		t.placeHeader(false)
		return
	}
	// Measure the native actions before reserving space. Leave room for
	// the search field and menu even if the reader is very narrow.
	layout := t.bar.Layout()
	layout.Activate()
	start := t.bar.ActionGeometry(t.slots["unread"].widget).X()
	margin := s.listPane.X() - start
	width := s.readerWidget.X() - start - layout.Spacing()
	available := toolbarWidth - t.bar.SizeHint().Width() + s.search.SizeHint().Width() - searchWidth
	if margin < 0 || s.listPane.Width() <= s.listPane.MinimumWidth() || width-margin < s.headerWidth() || width+layout.Spacing() > available {
		t.placeHeader(false)
		return
	}
	t.host.SetFixedWidth(width)
	t.hostLayout.SetContentsMargins(margin, 0, 0, 0)
	t.placeHeader(true)
}
