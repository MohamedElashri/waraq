package main

import (
	"maps"
	"runtime"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

type settingsValues struct {
	appearance                          store.Appearance
	timeline                            store.Timeline
	history                             store.HistoryLimit
	layout                              string
	hideRead, manualRead, notify, start bool
	syncMinutes, notificationMin        int
}

func (s *shell) settingsParent() *qt.QWidget {
	if s.settings != nil && s.settings.IsVisible() {
		return s.settings.QWidget
	}
	return s.QWidget
}

func (s *shell) showSettings() {
	if s.settings != nil && s.settings.IsVisible() {
		s.settings.Raise()
		s.settings.ActivateWindow()
		return
	}
	d := qt.NewQDialog(s.QWidget)
	s.settings = d
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Settings")
	d.OnDestroyed(func() {
		if s.settings == d {
			s.settings = nil
		}
	})
	unit := d.FontMetrics().LineSpacing()
	outer := qt.NewQVBoxLayout(d.QWidget)
	outer.SetContentsMargins(unit, unit, unit, unit)
	outer.SetSpacing(unit / 2)
	body := qt.NewQHBoxLayout2()
	body.SetSpacing(unit)
	outer.AddLayout2(body.QLayout, 1)

	categories := qt.NewQListWidget2()
	categories.SetAccessibleName("Settings categories")
	categories.SetUniformItemSizes(true)
	categories.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	styleScrollBar(categories.VerticalScrollBar())
	body.AddWidget(categories.QWidget)
	pages := qt.NewQStackedWidget2()
	body.AddWidget2(pages.QWidget, 1)
	page := func(label, icon string) *qt.QVBoxLayout {
		qt.NewQListWidgetItem10(qt.QIcon_FromTheme(icon), label, categories, 0)
		content := qt.NewQWidget2()
		layout := qt.NewQVBoxLayout(content)
		layout.SetContentsMargins(unit/2, unit/2, unit/2, unit/2)
		layout.SetSpacing(unit)
		scroll := qt.NewQScrollArea2()
		styleScrollBar(scroll.VerticalScrollBar())
		styleScrollBar(scroll.HorizontalScrollBar())
		scroll.SetFrameShape(qt.QFrame__NoFrame)
		scroll.SetFocusPolicy(qt.NoFocus)
		scroll.SetWidgetResizable(true)
		scroll.SetWidget(content)
		pages.AddWidget(scroll.QWidget)
		return layout
	}

	appearancePage := page("Appearance", "preferences-desktop-theme")
	appearance := settingsForm(appearancePage, unit)
	theme := settingsThemeChoice(appearance, s.appearance.Theme)
	changed, refreshReading := func() {}, func() {}
	withInterface := s.interfaceSettings(appearance, func() {
		refreshReading()
		changed()
	})
	layoutNames := make([]string, len(workspaceLayouts))
	layoutKeys := make([]string, len(workspaceLayouts))
	for i, layout := range workspaceLayouts {
		layoutNames[i], layoutKeys[i] = layout.label, layout.key
	}
	panes := settingsChoice(appearance, "Workspace &layout", layoutNames, "")
	panes.SetCurrentIndex(max(0, slices.Index(layoutKeys, s.workspace.Layout)))
	settingsButton(appearance, "Toolbar", "Configure Tool&bar...", s.tools.configure.Trigger)
	resetPanes := settingsButton(appearance, "Panes", "Reset &Pane Sizes", s.resetPanes.Trigger)
	appearancePage.AddStretch()

	reading := page("Reading", "preferences-desktop-font")
	readAppearance, markRead, updateReaderPreview := s.readerSettings(reading, theme, unit, withInterface, func() { changed() })
	refreshReading = updateReaderPreview

	libraryPage := page("Library", "folder-open")
	library := settingsForm(libraryPage, unit)
	order := settingsChoice(library, "&Article order", []string{"Newest first", "Oldest first"}, "")
	if s.timeline.OldestFirst {
		order.SetCurrentIndex(1)
	}
	densities := []string{"Compact", "", "Spacious"}
	density := settingsChoice(library, "Row &density", []string{"Compact", "Normal", "Spacious"}, "")
	density.SetCurrentIndex(max(0, slices.Index(densities, s.timeline.Density)))
	excerpts := settingsChoice(library, "&Excerpt lines", []string{"None", "1 line", "2 lines", "3 lines"}, "")
	excerpts.SetCurrentIndex(s.timeline.Excerpts)
	icons := settingsCheck(library, "Show feed &icons", !s.timeline.HideIcons)
	hideRead := settingsCheck(library, "&Hide read feeds", s.hideReadFeeds.IsChecked())
	settingsButton(library, "Sidebar", "Configure &Smart Feeds...", func() { s.configureSmartFeeds() })
	libraryPage.AddStretch()

	syncPage := page("Sync & Offline", "folder-sync")
	sync := settingsForm(syncPage, unit)
	start := settingsCheck(sync, "Reconnect &automatically", s.autoConnect.IsChecked())
	start.SetEnabled(s.autoConnect.IsEnabled())
	start.SetToolTip(s.autoConnect.ToolTip())
	notify := settingsCheck(sync, "Show &notifications for new articles", s.notify.IsChecked())
	notify.SetEnabled(s.notify.IsEnabled())
	readSyncPreferences := s.syncPreferenceFields(sync, notify, func() { changed() })
	if !s.autoConnect.IsEnabled() {
		settingsHint(sync, "Connect a FreshRSS account to change refresh and notification settings.")
	}
	history := newHistoryFields(sync, s.historyLimit)
	sync.AddRowWithWidget(history.info.QWidget)
	settingsButton(sync, "Storage", "&Cache Storage...", s.showCacheStorage).SetEnabled(s.db != nil)
	clearCache := qt.NewQToolButton2()
	clearCache.SetDefaultAction(s.pictures.clear)
	clearCache.SetToolButtonStyle(qt.ToolButtonTextOnly)
	sync.AddRow(nil, clearCache.QWidget)
	syncPage.AddStretch()

	shortcutsPage := page("Shortcuts", "preferences-desktop-keyboard")
	readShortcuts := s.shortcutSettings(shortcutsPage, unit, func() { changed() })

	fitCategories := func() {
		metrics := categories.FontMetrics()
		line := metrics.LineSpacing()
		size := qt.NewQSize2(0, 2*line)
		defer size.Delete()
		width := 0
		for i := range categories.Count() {
			item := categories.Item(i)
			item.SetSizeHint(size)
			width = max(width, metrics.HorizontalAdvance(item.Text()))
		}
		categories.SetFixedWidth(width + 4*line)
	}
	fitCategories()
	categories.OnChangeEvent(func(super func(*qt.QEvent), e *qt.QEvent) {
		super(e)
		if e.Type() == qt.QEvent__FontChange {
			fitCategories()
		}
	})
	categories.OnCurrentRowChanged(pages.SetCurrentIndex)
	categories.SetCurrentRow(0)
	qt.QWidget_SetTabOrder(categories.QWidget, theme.QWidget)
	problem := qt.NewQLabel2()
	problem.SetWordWrap(true)
	problem.Hide()
	outer.AddWidget(problem.QWidget)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Ok | qt.QDialogButtonBox__Apply | qt.QDialogButtonBox__Cancel)
	outer.AddWidget(buttons.QWidget)
	applyButton := buttons.Button(qt.QDialogButtonBox__Apply)

	values := func() settingsValues {
		syncMinutes, notificationMin := readSyncPreferences()
		return settingsValues{
			appearance: readAppearance(),
			timeline: store.Timeline{Density: densities[density.CurrentIndex()], Excerpts: excerpts.CurrentIndex(),
				OldestFirst: order.CurrentIndex() == 1, HideIcons: !icons.IsChecked()},
			history: history.limit(), layout: layoutKeys[panes.CurrentIndex()], hideRead: hideRead.IsChecked(),
			manualRead: !markRead.IsChecked(), notify: notify.IsChecked(), start: start.IsChecked(),
			syncMinutes: syncMinutes, notificationMin: notificationMin,
		}
	}
	saved := values()
	savedShortcuts, _ := readShortcuts()
	changed = func() {
		draft := values()
		keys, message := readShortcuts()
		applyButton.SetEnabled(message == "" && (draft != saved || !maps.Equal(keys, savedShortcuts)))
		resetPanes.SetEnabled(draft.layout == saved.layout)
		problem.SetText(message)
		problem.SetVisible(message != "")
	}
	apply := func() bool {
		next := values()
		keys, message := readShortcuts()
		if message != "" {
			problem.SetText(message)
			problem.Show()
			categories.SetCurrentRow(categories.Count() - 1)
			return false
		}
		if next != saved || !maps.Equal(keys, savedShortcuts) {
			if message := s.applySettings(next, keys); message != "" {
				problem.SetText(message)
				problem.Show()
				return false
			}
			saved = next
			savedShortcuts = keys
		}
		problem.Hide()
		changed()
		return true
	}
	for _, control := range []*qt.QComboBox{theme, panes, order, density, excerpts, history.mode} {
		control.OnCurrentIndexChanged(func(int) { changed() })
	}
	for _, control := range []*qt.QCheckBox{markRead, icons, hideRead, notify, start} {
		control.OnToggled(func(bool) { changed() })
	}
	history.amount.OnValueChanged(func(int) { changed() })
	applyButton.OnClicked(func() { apply() })
	buttons.OnAccepted(func() {
		if apply() {
			d.Accept()
		}
	})
	buttons.OnRejected(d.Reject)
	changed()
	fitWindow(d.QWidget, 46*unit, 34*unit)
	categories.SetFocus()
	d.Open()
}

func settingsForm(page *qt.QVBoxLayout, unit int) *qt.QFormLayout {
	form := qt.NewQFormLayout2()
	form.SetFieldGrowthPolicy(qt.QFormLayout__AllNonFixedFieldsGrow)
	form.SetRowWrapPolicy(qt.QFormLayout__WrapLongRows)
	form.SetVerticalSpacing(unit / 2)
	page.AddLayout(form.QLayout)
	return form
}

func settingsChoice(form *qt.QFormLayout, label string, options []string, selected string) *qt.QComboBox {
	box := qt.NewQComboBox2()
	box.SetAccessibleName(strings.ReplaceAll(label, "&", ""))
	box.AddItems(options)
	box.SetCurrentText(selected)
	form.AddRow3(label, box.QWidget)
	return box
}

func settingsThemeChoice(form *qt.QFormLayout, selected string) *qt.QComboBox {
	box := settingsChoice(form, "App &theme", themes, selected)
	model := qt.UnsafeNewQStandardItemModel(box.Model().UnsafePointer())
	darkStart := len(themes) - len(darkThemeNames)
	lightStart := darkStart - len(lightThemeNames)
	box.InsertItem(darkStart, "Dark themes")
	model.Item(darkStart).SetFlags(qt.NoItemFlags)
	box.InsertItem(lightStart, "Light themes")
	model.Item(lightStart).SetFlags(qt.NoItemFlags)

	useBoundedSettingsPopup(box)
	view := box.View()
	box.SetMaxVisibleItems(14)
	delegate := qt.NewQStyledItemDelegate2(view.QObject)
	delegate.OnInitStyleOption(func(base func(*qt.QStyleOptionViewItem, *qt.QModelIndex), option *qt.QStyleOptionViewItem, index *qt.QModelIndex) {
		base(option, index)
		if index.Flags() == qt.NoItemFlags {
			// These rows are headings. Keep them legible while skipping them in navigation.
			option.SetState(option.State() | qt.QStyle__State_Enabled)
			font := option.Font()
			font.SetBold(true)
			option.SetFont(*font)
			runtime.KeepAlive(font)
		}
	})
	view.SetItemDelegate(delegate.QAbstractItemDelegate)
	return box
}

func settingsFontChoice(form *qt.QFormLayout, label, defaultLabel string, families []string) *qt.QComboBox {
	box := settingsChoice(form, label, append([]string{defaultLabel}, families...), "")
	box.SetSizeAdjustPolicy(qt.QComboBox__AdjustToMinimumContentsLengthWithIcon)
	box.SetMinimumContentsLength(16)

	useBoundedSettingsPopup(box)
	return box
}

// Menu-style popups ignore the row limit and scroll when the pointer rests
// on an arrow. Keep long option lists in a bounded popup with a scrollbar.
func useBoundedSettingsPopup(box *qt.QComboBox) {
	style := qt.NewQProxyStyle2(box.Style().ObjectName())
	style.SetParent(box.QObject)
	style.OnStyleHint(func(base func(qt.QStyle__StyleHint, *qt.QStyleOption, *qt.QWidget, *qt.QStyleHintReturn) int,
		hint qt.QStyle__StyleHint, option *qt.QStyleOption, widget *qt.QWidget, result *qt.QStyleHintReturn) int {
		if hint == qt.QStyle__SH_ComboBox_Popup {
			return 0
		}
		return base(hint, option, widget, result)
	})
	box.SetStyle(style.QStyle)
	view := box.View()
	view.SetVerticalScrollBarPolicy(qt.ScrollBarAsNeeded)
	styleScrollBar(view.VerticalScrollBar())
}

func settingsCheck(form *qt.QFormLayout, label string, checked bool) *qt.QCheckBox {
	check := qt.NewQCheckBox3(label)
	check.SetAccessibleName(strings.ReplaceAll(label, "&", ""))
	check.SetChecked(checked)
	form.AddRowWithWidget(check.QWidget)
	return check
}

func settingsButton(form *qt.QFormLayout, label, title string, action func()) *qt.QPushButton {
	button := qt.NewQPushButton3(title)
	button.SetAutoDefault(false)
	button.SetSizePolicy2(qt.QSizePolicy__Fixed, qt.QSizePolicy__Fixed)
	button.OnClicked(action)
	form.AddRow3(label, button.QWidget)
	return button
}

func settingsHint(form *qt.QFormLayout, text string) {
	hint := qt.NewQLabel3(text)
	hint.SetWordWrap(true)
	form.AddRowWithWidget(hint.QWidget)
}

func (s *shell) applySettings(next settingsValues, shortcuts map[string]string) string {
	if s.bulk.saving {
		return "Wait for the current article changes to finish saving, then apply settings again."
	}
	if s.db != nil {
		var id int64
		if s.session != nil {
			id = s.session.account
		}
		view := s.currentView()
		view.Appearance, view.Timeline, view.History = next.appearance, next.timeline, next.history
		view.Workspace.Layout, view.Workspace.HideReadFeeds = next.layout, next.hideRead
		view.Workspace.Shortcuts = maps.Clone(shortcuts)
		view.AutoConnect, view.ManualRead, view.Notify = next.start, next.manualRead, next.notify
		view.SyncMinutes, view.NotificationMin = next.syncMinutes, next.notificationMin
		view.Changes = nil
		if s.historyLimit != next.history {
			view.FullHistoryHead = ""
		}
		if err := s.db.SaveView(id, view, false); err != nil {
			return "Could not save settings. Check the local library and try again."
		}
	}
	s.applyAppearance(next.appearance)
	if next.layout != s.workspace.Layout {
		s.layouts[next.layout].Trigger()
	}
	s.applyTimeline(next.timeline)
	s.hideReadFeeds.SetChecked(next.hideRead)
	s.readOnLeave.SetChecked(!next.manualRead)
	s.notify.SetChecked(next.notify)
	s.applySyncPreferences(next.syncMinutes, next.notificationMin)
	s.workspace.Shortcuts = maps.Clone(shortcuts)
	s.applyShortcuts(s.workspace.Shortcuts)
	s.changeHistoryLimit(next.history)
	if s.autoConnect.IsChecked() != next.start {
		s.autoConnect.Trigger()
	}
	return ""
}
