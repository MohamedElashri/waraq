package main

import (
	"fmt"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
)

type bulkControls struct {
	undoTimer                                            *qt.QTimer
	initial                                              map[string]bool
	unreadRows                                           []int
	ranges                                               []*qt.QAction
	includeNew                                           *qt.QAction
	menu                                                 *qt.QMenu
	read, unreadAction, star, unstar, selectAll, markAll *qt.QAction
	undo                                                 *qt.QToolButton
	stack                                                []flagChange
	saving                                               bool
	selected                                             map[string]bool
	summary                                              string
	matches, unread                                      int
	allRead, allStarred                                  bool
}

func (s *shell) selectionCommands() {
	b := &s.bulk
	b.menu = s.menu.AddMenuWithTitle("Selection")
	action := func(name string, fn func()) *qt.QAction {
		a := qt.NewQAction5(name, s.QObject)
		a.OnTriggered(fn)
		b.menu.AddAction(a)
		return a
	}
	b.read = action("Mark Read", func() { s.setSelected(freshrss.Read, true) })
	b.unreadAction = action("Mark Unread", func() { s.setSelected(freshrss.Read, false) })
	b.star = action("Star", func() { s.setSelected(freshrss.Starred, true) })
	b.unstar = action("Unstar", func() { s.setSelected(freshrss.Starred, false) })
	b.menu.AddAction(s.full.prepare)
	b.menu.AddSeparator()
	b.selectAll = action("Select All Articles", func() {
		s.focusAction.SetChecked(false)
		s.list.SetFocus()
		s.list.SelectAll()
	})
	shortcut(b.selectAll, "Ctrl+A")
	b.selectAll.SetShortcutContext(qt.WidgetShortcut)
	s.list.AddAction(b.selectAll)
	b.markAll = action("Mark All Read", s.markAllRead)
	b.markAll.SetToolTip("Mark unread articles present when you entered this view")
	b.includeNew = action("Mark All Including New Arrivals", func() { s.markRange(includeArrivals) })
	for _, kind := range []readRange{above, below, dayOld, weekOld, monthOld} {
		b.ranges = append(b.ranges, action("", func() { s.markRange(kind) }))
	}
	s.articleMenu.AddSeparator()
	s.articleMenu.AddActions(b.ranges[:2])
	s.timelineMenu.AddSeparator()
	s.timelineMenu.AddAction(b.selectAll)
	s.timelineMenu.AddAction(b.markAll)
	s.timelineMenu.AddAction(b.includeNew)
	s.timelineMenu.AddActions(b.ranges)

	undo := b.undo.DefaultAction()
	shortcut(undo, "Ctrl+Z")
	undo.SetAutoRepeat(false)
	s.AddAction(undo)
	b.menu.AddSeparator()
	b.menu.AddAction(undo)
	s.articleMenu.AddSeparator()
	s.articleMenu.AddAction(undo)
}

func (s *shell) selectionChanged() {
	rows := s.list.SelectedItems()
	b := &s.bulk
	b.selected = nil
	if len(rows) > 1 {
		b.selected = make(map[string]bool, len(rows))
		for _, row := range rows {
			b.selected[s.items[s.list.Row(row)].id] = true
		}
	} else if len(rows) == 1 {
		previous := s.current
		s.previewRow(s.list.Row(rows[0]))
		// A range can shrink to a single preview without an open command.
		// Ordinary clicks refilter on release so the target stays under the mouse.
		if previous != nil && previous != s.current && (previous.id == s.readingID || previous.read &&
			(s.unreadOnly.IsChecked() || s.filters[s.active].key == "unread")) &&
			qt.QGuiApplication_KeyboardModifiers()&(qt.ControlModifier|qt.ShiftModifier) != 0 {
			s.update(true)
			return
		}
	}
	s.updateActions()
}

// Rebuild a group by article ID after a refresh, reorder or flag change.
// Qt may keep hidden indexes selected, so only restore matching rows.
func (s *shell) restoreSelection(current int) {
	b := &s.bulk
	if len(b.selected) > 1 {
		group := qt.NewQItemSelection2()
		defer group.Delete()
		first, start := -1, -1
		kept := make(map[string]bool)
		for i := 0; i <= len(s.items); i++ {
			if i < len(s.items) && b.selected[s.items[i].id] && !s.list.Item(i).IsHidden() {
				kept[s.items[i].id] = true
				if first < 0 {
					first = i
				}
				if start < 0 {
					start = i
				}
			} else if start >= 0 {
				group.Select(s.list.IndexFromItem(s.list.Item(start)), s.list.IndexFromItem(s.list.Item(i-1)))
				start = -1
			}
		}
		if len(kept) > 1 {
			b.selected = kept
			// The range endpoint can differ from the article in the reader.
			current = s.list.CurrentRow()
			if current < 0 || !kept[s.items[current].id] {
				current = first
			}
			s.list.SetCurrentRow2(current, qt.QItemSelectionModel__NoUpdate)
			s.list.SelectionModel().Select2(group, qt.QItemSelectionModel__ClearAndSelect)
			return
		}
		b.selected = nil
	}
	s.list.SetCurrentRow2(current, qt.QItemSelectionModel__ClearAndSelect)
}

func (s *shell) clearGroup() {
	if len(s.bulk.selected) > 0 {
		s.bulk.selected = nil
		s.update(true)
	}
}

func (s *shell) updateFlagActions() {
	b := &s.bulk
	s.total.SetText(b.summary)
	n, read, starred := 0, 0, 0
	if len(b.selected) > 1 {
		n = len(b.selected)
		s.total.SetText(fmt.Sprintf("%d selected", n))
		for i := range s.items {
			a := &s.items[i]
			if b.selected[a.id] {
				if a.read {
					read++
				}
				if a.starred {
					starred++
				}
			}
		}
	} else if a := s.current; a != nil {
		n = 1
		if a.read {
			read++
		}
		if a.starred {
			starred++
		}
	}
	b.allRead, b.allStarred = n > 0 && read == n, n > 0 && starred == n
	// Unstarring can leave an article open outside the Starred timeline.
	// Selection commands require actual timeline rows.
	ready := !b.saving && s.index.cancel == nil
	selected := ready && (len(b.selected) > 1 || len(s.list.SelectedItems()) > 0)
	b.read.SetEnabled(selected && read < n)
	b.unreadAction.SetEnabled(selected && read > 0)
	b.star.SetEnabled(selected && starred < n)
	b.unstar.SetEnabled(selected && starred > 0)
	b.selectAll.SetEnabled(b.matches > 0)
	s.rangeActions()
	s.read.DefaultAction().SetEnabled(ready && n > 0)
	s.star.DefaultAction().SetEnabled(ready && n > 0)
	label, icon := "Mark Read", "mail-unread"
	if b.allRead {
		label, icon = "Mark Unread", "mail-read"
	}
	if s.read.DefaultAction().Text() != label {
		s.read.DefaultAction().SetText(label)
		s.read.DefaultAction().SetToolTip(label + " (M)")
	}
	s.read.DefaultAction().SetIcon(s.symbol(icon))
	s.star.DefaultAction().SetChecked(b.allStarred)
	if b.allStarred {
		s.star.DefaultAction().SetIcon(s.symbol("starred"))
		s.star.DefaultAction().SetText("Unstar")
	} else {
		s.star.DefaultAction().SetIcon(s.symbol("non-starred"))
		s.star.DefaultAction().SetText("Star")
	}
	s.star.DefaultAction().SetToolTip(s.star.DefaultAction().Text() + " (S)")
	s.updateUndo()
}

type readRange int

const (
	above readRange = iota
	below
	dayOld
	weekOld
	monthOld
	originalResults
	includeArrivals
)

func (s *shell) readTargets(kind readRange) []string {
	var ids []string
	s.eachTarget(kind, func(id string) { ids = append(ids, id) })
	return ids
}

func (s *shell) eachTarget(kind readRange, visit func(string)) {
	row := s.list.CurrentRow()
	days := map[readRange]int{dayOld: 1, weekOld: 7, monthOld: 30}[kind]
	cutoff := time.Now().AddDate(0, 0, -days)
	for _, i := range s.bulk.unreadRows {
		a := &s.items[i]
		if kind != includeArrivals && !s.bulk.initial[a.id] {
			continue
		}
		if kind == above && (row < 0 || i >= row) || kind == below && (row < 0 || i <= row) {
			continue
		}
		if days > 0 && (a.published.IsZero() || a.published.Unix() <= 0 || !a.published.Before(cutoff)) {
			continue
		}
		visit(a.id)
	}
}

func (s *shell) rangeActions() {
	b := &s.bulk
	set := func(a *qt.QAction, label string, n int) {
		a.SetText(fmt.Sprintf("%s (%d)", label, n))
		a.SetEnabled(n > 0 && !b.saving && s.index.cancel == nil)
	}
	count := func(kind readRange) int {
		n := 0
		s.eachTarget(kind, func(string) { n++ })
		return n
	}
	n := count(originalResults)
	set(b.markAll, "Mark All Read in View", n)
	set(b.includeNew, "Mark All Including New Arrivals", b.unread)
	b.includeNew.SetVisible(b.unread > n)
	for i, label := range []string{"Mark Above Read", "Mark Below Read", "Mark Read - Older Than 1 Day", "Mark Read - Older Than 7 Days", "Mark Read - Older Than 30 Days"} {
		set(b.ranges[i], label, count(readRange(i)))
	}
}
