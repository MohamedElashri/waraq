package main

import (
	"slices"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func defaultTimeline() store.Timeline {
	return store.Timeline{Excerpts: 2}
}

func (s *shell) timelineOptions() *qt.QToolButton {
	menu := qt.NewQMenu4("Timeline", s.QWidget)
	s.timelineMenu = menu
	var checks []func()
	choice := func(parent *qt.QMenu, group *qt.QActionGroup, label string, checked func(store.Timeline) bool, change func(*store.Timeline)) *qt.QAction {
		a := qt.NewQAction5(label, parent.QObject)
		a.SetCheckable(true)
		if group != nil {
			group.AddAction(a)
		}
		checks = append(checks, func() { a.SetChecked(checked(s.timeline)) })
		a.OnTriggered(func() {
			next := s.timeline
			change(&next)
			s.applyTimeline(next)
		})
		parent.AddAction(a)
		return a
	}
	order := qt.NewQActionGroup(menu.QObject)
	choice(menu, order, "Newest First", func(t store.Timeline) bool { return !t.OldestFirst }, func(t *store.Timeline) { t.OldestFirst = false })
	choice(menu, order, "Oldest First", func(t store.Timeline) bool { return t.OldestFirst }, func(t *store.Timeline) { t.OldestFirst = true })
	menu.AddSeparator()
	density := menu.AddMenuWithTitle("Row Density")
	rows := qt.NewQActionGroup(density.QObject)
	for i, label := range []string{"Compact", "Normal", "Spacious"} {
		value := []string{"Compact", "", "Spacious"}[i]
		choice(density, rows, label, func(t store.Timeline) bool { return t.Density == value }, func(t *store.Timeline) { t.Density = value })
	}
	lines := menu.AddMenuWithTitle("Excerpt Lines")
	excerpts := qt.NewQActionGroup(lines.QObject)
	for i, label := range []string{"None", "1 Line", "2 Lines", "3 Lines"} {
		choice(lines, excerpts, label, func(t store.Timeline) bool { return t.Excerpts == i }, func(t *store.Timeline) { t.Excerpts = i })
	}
	icons := choice(menu, nil, "Show Feed Icons", func(t store.Timeline) bool { return !t.HideIcons }, func(t *store.Timeline) { t.HideIcons = !t.HideIcons })
	icons.SetToolTip("Show FreshRSS icons in the library, timeline and article header.")
	menu.AddSeparator()
	reset := qt.NewQAction5("Restore Timeline Defaults", menu.QObject)
	reset.OnTriggered(func() { s.applyTimeline(defaultTimeline()) })
	menu.AddAction(reset)
	menu.OnAboutToShow(func() {
		for _, check := range checks {
			check()
		}
		reset.SetEnabled(s.timeline != defaultTimeline())
	})
	button := tool("Timeline", "Timeline options", s.symbol("view-list-details"))
	s.tools.options = button
	button.SetAccessibleName("Timeline options")
	button.SetToolButtonStyle(qt.ToolButtonIconOnly)
	button.SetMenu(menu)
	button.SetPopupMode(qt.QToolButton__InstantPopup)
	return button
}

// Incoming snapshots use newest-first order. Never reverse the live slice:
// the current article and visible scroll anchor still refer to it.
func (s *shell) ordered(items []article) []article {
	if !s.timeline.OldestFirst {
		return items
	}
	result := slices.Clone(items)
	slices.Reverse(result)
	return result
}

func (s *shell) applyTimeline(next store.Timeline) {
	old := s.timeline
	if next == old {
		return
	}
	items := s.items
	if next.OldestFirst != old.OldestFirst {
		items = s.ordered(items)
	}
	s.timeline = next
	if old.HideIcons != next.HideIcons {
		s.resetFeedIcons()
		s.loadFeedIcons()
	}
	if old.OldestFirst != next.OldestFirst {
		s.load(items)
		if item := s.list.CurrentItem(); item != nil && !item.IsHidden() {
			s.list.ScrollToItem(item)
		}
	} else if old.Density != next.Density || old.Excerpts != next.Excerpts {
		s.resizeRows()
	}
	s.list.Viewport().Update()
}

func (s *shell) resizeRows() {
	top := s.list.ItemAt2(0, 0)
	offset := 0
	if top != nil {
		offset = s.list.VisualItemRect(top).Top()
	}
	size := qt.NewQSize2(1, s.rowHeight())
	defer size.Delete()
	for i := range s.items {
		s.list.Item(i).SetSizeHint(size)
	}
	s.list.DoItemsLayout()
	if top != nil {
		bar := s.list.VerticalScrollBar()
		bar.SetValue(bar.Value() + s.list.VisualItemRect(top).Top() - max(offset, 1-size.Height()))
	}
}
