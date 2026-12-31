package main

import (
	"context"
	"fmt"
	"slices"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

type changeSource int

const (
	articleOpen changeSource = iota
	explicitEdit
	undoEdit
)

// Only record articles that actually changed. Since each command sets one
// boolean flag to a common value, undo can restore all of them in one batch.
type flagChange struct {
	ids   []string
	flag  string
	value bool
}

func (a *article) flagValue(flag string) bool {
	if flag == freshrss.Read {
		return a.read
	}
	return a.starred
}

func (s *shell) setSelected(flag string, value bool) {
	change := flagChange{flag: flag, value: value}
	if len(s.bulk.selected) == 0 {
		if s.current != nil && s.current.flagValue(flag) != value {
			change.ids = []string{s.current.id}
		}
	} else {
		for i := range s.items {
			a := &s.items[i]
			if s.bulk.selected[a.id] && a.flagValue(flag) != value {
				change.ids = append(change.ids, a.id)
			}
		}
	}
	s.commitChange(change, explicitEdit)
}

func (s *shell) markAllRead() {
	change := flagChange{flag: freshrss.Read, value: true}
	for i := range s.items {
		if !s.items[i].read && !s.list.Item(i).IsHidden() {
			change.ids = append(change.ids, s.items[i].id)
		}
	}
	s.commitChange(change, explicitEdit)
}

// Opening an article is navigation, not an explicit flag command.
func (s *shell) change(flag string, value bool) {
	s.commitChange(flagChange{[]string{s.current.id}, flag, value}, articleOpen)
}

func (s *shell) updateUndo() {
	b := &s.bulk
	a := b.undo.DefaultAction()
	a.SetEnabled(!b.saving && len(b.stack) > 0)
	b.undo.SetVisible(b.saving || len(b.stack) > 0 && b.undoTimer.IsActive())
	s.updateFooter()
	if b.saving {
		a.SetText("Saving changes...")
		return
	}
	if len(b.stack) == 0 {
		a.SetText("Undo")
		return
	}
	last := b.stack[len(b.stack)-1]
	label := "Star"
	if last.flag == freshrss.Read {
		label = "Mark Read"
		if !last.value {
			label = "Mark Unread"
		}
	} else if !last.value {
		label = "Unstar"
	}
	a.SetText(fmt.Sprintf("Undo %s (%d)", label, len(last.ids)))
}

func (s *shell) undoChange() {
	b := &s.bulk
	if len(b.stack) == 0 || b.saving {
		return
	}
	last := b.stack[len(b.stack)-1]
	current := make(map[string]bool, len(s.items))
	for i := range s.items {
		a := &s.items[i]
		current[a.id] = a.flagValue(last.flag)
	}
	// A later refresh or open may have removed or restored some targets.
	var ids []string
	for _, id := range last.ids {
		if v, ok := current[id]; ok && v == last.value {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		b.stack = slices.Delete(b.stack, len(b.stack)-1, len(b.stack))
		s.updateUndo()
		s.StatusBar().ShowMessage2("These articles are already restored or no longer cached.", 3000)
		return
	}
	s.commitChange(flagChange{ids, last.flag, !last.value}, undoEdit)
}

func (s *shell) commitChange(change flagChange, source changeSource) {
	b, c := &s.bulk, s.session
	if b.saving || len(change.ids) == 0 {
		return
	}
	done := func(edits []store.Edit, err error) {
		b.saving = false
		if err != nil {
			s.update(true)
			s.StatusBar().ShowMessage2("Could not save changes. Check local storage and try again.", 5000)
			return
		}
		// A refresh or a sort can replace all row pointers during the write.
		changed := make(map[string]bool, len(change.ids))
		for _, id := range change.ids {
			changed[id] = true
		}
		before := b.matches
		scroll := s.list.VerticalScrollBar()
		top := s.list.ItemAt2(0, 0)
		y, offset := scroll.Value(), 0
		if top != nil {
			offset = s.list.VisualItemRect(top).Top()
		}
		for i := range s.items {
			a := &s.items[i]
			if changed[a.id] {
				if change.flag == freshrss.Read {
					a.read = change.value
				} else {
					a.starred = change.value
				}
				a.labelRow(s.list.Item(i))
			}
		}
		switch source {
		case undoEdit:
			b.stack = slices.Delete(b.stack, len(b.stack)-1, len(b.stack))
		case explicitEdit:
			b.stack = append(b.stack, change)
			if len(b.stack) > 20 {
				b.stack = slices.Delete(b.stack, 0, 1)
			}
		}
		if source != articleOpen {
			b.undoTimer.Start(8000)
		}
		s.update(true)
		// If the top row left Unread, let the next row take its place.
		// Selecting a partially visible top row can also make Qt scroll
		// it into view even when no rows were removed.
		if top != nil && s.list.IsVisible() && (before != b.matches || top.IsSelected()) {
			s.list.DoItemsLayout()
			if !top.IsHidden() {
				y = scroll.Value() + s.list.VisualItemRect(top).Top() - offset
			}
			scroll.SetValue(y)
		}
		if c != nil {
			s.enqueue(edits, changed)
		}
	}
	if c == nil {
		done(nil, nil)
		return
	}
	db, account := s.db, c.account
	if len(change.ids) == 1 {
		edit, err := db.Change(account, change.ids[0], change.flag, change.value)
		done([]store.Edit{edit}, err)
		return
	}
	b.saving = true
	s.updateFlagActions()
	background(c.ctx, func(ctx context.Context) ([]store.Edit, error) {
		return db.ChangeMany(ctx, account, change.ids, change.flag, change.value)
	}, done)
}
