package main

import (
	"slices"

	"waraq/internal/store"
)

type visit struct {
	filter             store.SearchFilter
	id, scope, query   string
	unreadOnly, reader bool
}

// The cursor counts visits through the current one. Previews never enter
// history, so Back from a preview can return to the last explicit open.
type readingHistory struct {
	visits []visit
	cursor int
}

func (s *shell) currentVisit() *visit {
	h := &s.history
	if h.cursor == 0 || s.current == nil || h.visits[h.cursor-1].id != s.current.id {
		return nil
	}
	// A filter can preview the same article in a different timeline.
	v := &h.visits[h.cursor-1]
	if v.filter != s.advanced || v.scope != s.filters[s.active].key || v.query != s.search.Text() || v.unreadOnly != s.unreadOnly.IsChecked() {
		return nil
	}
	return v
}

func (s *shell) recordVisit() {
	v := visit{filter: s.advanced, id: s.current.id, scope: s.filters[s.active].key, query: s.search.Text(), unreadOnly: s.unreadOnly.IsChecked(), reader: s.full.page.on}
	if current := s.currentVisit(); current != nil {
		*current = v
		return
	}
	h := &s.history
	h.visits = append(h.visits[:h.cursor], v)
	const limit = 100
	if len(h.visits) > limit {
		h.visits = slices.Delete(h.visits, 0, 1)
	}
	h.cursor = len(h.visits)
}

// A refresh or reconnect can remove cached articles or reorder every row.
func (s *shell) pruneHistory() {
	h := &s.history
	if len(h.visits) == 0 && len(s.positions) == 0 {
		return
	}
	available := make(map[string]bool, len(s.items))
	for i := range s.items {
		available[s.items[i].id] = true
	}
	for id := range s.positions {
		if !available[id] {
			delete(s.positions, id)
		}
	}
	kept := h.visits[:0]
	cursor := 0
	for i, v := range h.visits {
		if available[v.id] {
			kept = append(kept, v)
			if i < h.cursor {
				cursor++
			}
		}
	}
	h.visits, h.cursor = kept, cursor
}

func (s *shell) backIndex() int {
	i := s.history.cursor - 1
	if s.currentVisit() != nil {
		i--
	}
	return i
}

func (s *shell) updateHistoryActions() {
	s.back.SetEnabled(s.backIndex() >= 0)
	s.forward.SetEnabled(s.history.cursor < len(s.history.visits))
}

func (s *shell) revisit(direction int) {
	index := s.history.cursor
	if direction < 0 {
		index = s.backIndex()
	}
	if index < 0 || index >= len(s.history.visits) {
		return
	}
	v := s.history.visits[index]
	row := slices.IndexFunc(s.items, func(a article) bool { return a.id == v.id })
	if row < 0 {
		return
	}
	s.leaveArticle()
	s.bulk.selected = nil
	s.history.cursor = index + 1
	s.bulk.initial = nil
	s.selectScope(v.scope)
	if s.filters[s.active].key != v.scope {
		s.selectScope("all")
		// A hidden or removed feed must not trap Back on this visit.
		s.history.visits[index].scope = "all"
	}
	s.advanced = v.filter
	s.unreadOnly.SetChecked(v.unreadOnly)
	s.search.BlockSignals(true)
	s.search.SetText(v.query)
	s.search.BlockSignals(false)
	// Keep the read article selected in Unread. Replaying a visit
	// never marks an article read or requests Reader View from the publisher.
	s.current = &s.items[row]
	s.full.page.reset(s.current)
	s.full.page.on = v.reader && s.current.readerHTML != ""
	s.render()
	s.update(true)
	s.showCompactPage(compactReader)
	if !s.list.Item(row).IsHidden() {
		s.list.ScrollToItem(s.list.Item(row))
	}
	if !s.list.IsVisible() || s.search.HasFocus() || s.tree.HasFocus() {
		s.view.SetFocus()
	}
}

func (s *shell) leaveArticle() {
	s.closeArticleFind()
	s.rememberPosition()
}

// Keep unsaved offsets separate from snapshots arriving from the sync worker.
func (s *shell) articlePositions() store.Positions {
	if pos, ok := s.positions[s.current.id]; ok {
		return pos
	}
	return s.current.positions
}

func (s *shell) position() store.Position {
	p := s.articlePositions()
	if s.full.page.on {
		return p.Reader
	}
	return p.Feed
}

// Qt estimates the scrollbar range while laying out long documents. Measure
// the document itself so a second visit at the same width uses the same range.
func (s *shell) articleRange() int {
	return max(0, s.view.Document().Size().ToSize().Height()-s.view.Viewport().Height())
}

func (s *shell) scrollPosition() store.Position {
	bar := s.view.VerticalScrollBar()
	pos := store.Position{Scroll: bar.Value(), Max: bar.Maximum()}
	if pos.Scroll > 0 {
		pos.Max = s.articleRange()
	}
	return pos
}

func (s *shell) rememberPosition() {
	if s.current == nil {
		return
	}
	pos := s.scrollPosition()
	old := s.position()
	if pos.Max <= 0 || pos == old || pos.Scroll == 0 && old.Scroll == 0 {
		return
	}
	p := s.articlePositions()
	if s.full.page.on {
		p.Reader = pos
	} else {
		p.Feed = pos
	}
	if s.positions == nil {
		s.positions = make(map[string]store.Positions)
	}
	s.positions[s.current.id] = p
	s.counts()
	s.list.Viewport().Update()
}

func (s *shell) restorePosition() {
	s.scrollToPosition(s.position())
}

func (s *shell) scrollToPosition(pos store.Position) {
	offset := 0
	if pos.Max > 0 && pos.Scroll > 0 {
		// Match the exact pixel when layout is unchanged, and the same fraction
		// of the document after a change of font, column width or window size.
		offset = int(float64(pos.Scroll)*float64(s.articleRange())/float64(pos.Max) + 0.5)
	}
	s.view.VerticalScrollBar().SetValue(offset)
}

// Prefer an unfinished Reader View when its text is still cached.
func (s *shell) progress(a *article) (store.Position, bool) {
	p, ok := s.positions[a.id]
	if !ok {
		p = a.positions
	}
	if a.readerHTML != "" && p.Reader.Scroll > 0 && p.Reader.Scroll < p.Reader.Max {
		return p.Reader, true
	}
	if p.Feed.Scroll > 0 && p.Feed.Scroll < p.Feed.Max {
		return p.Feed, false
	}
	return store.Position{}, false
}

func (s *shell) toggleLater() {
	if s.current == nil {
		return
	}
	id := s.current.id
	value := !s.later[id]
	if s.session != nil {
		if err := s.db.SetReadLater(s.session.account, id, value); err != nil {
			s.readLater.SetChecked(!value)
			s.StatusBar().ShowMessage2("Could not save Read Later. Check local storage.", 4000)
			return
		}
	}
	if s.later == nil {
		s.later = map[string]bool{}
	}
	if value {
		s.later[id] = true
	} else {
		delete(s.later, id)
	}
	s.update(true)
}
