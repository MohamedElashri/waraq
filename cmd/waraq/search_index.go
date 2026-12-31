package main

import (
	"context"
	"strings"
	"unicode"
)

func vocalization(r rune) bool {
	return r >= '\u064b' && r <= '\u0652' || r == '\u0670' || r == '\u0640'
}

func searchKey(text string) string {
	return strings.Map(func(r rune) rune {
		if isIsolate(r) || vocalization(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

type searchable struct{ title, body, reader string }
type indexedStory struct {
	searchable
	feedKey, readerKey string
	hit                bool
}
type searchIndex struct {
	query  string
	rows   []indexedStory
	cancel context.CancelFunc
}

func (s *shell) stopSearch() {
	if s.index.cancel != nil {
		s.index.cancel()
		s.index.cancel = nil
	}
}

// Workers only see immutable strings, never live Qt objects or editable flags.
// Reuse normalized text across queries and narrow existing hits when typing.
func (s *shell) searchWork(query string) func(context.Context) (searchIndex, error) {
	previous := s.index
	rows := make([]indexedStory, len(s.items))
	for i, a := range s.items {
		rows[i].searchable = searchable{a.name, a.text, a.readerText}
	}
	return func(ctx context.Context) (searchIndex, error) {
		for i := range rows {
			if err := ctx.Err(); err != nil {
				return searchIndex{}, err
			}
			r := &rows[i]
			if i < len(previous.rows) && r.searchable == previous.rows[i].searchable {
				*r = previous.rows[i]
				if previous.query != "" && !r.hit && strings.HasPrefix(query, previous.query) {
					continue
				}
			} else {
				r.feedKey = searchKey(r.title + " " + r.body)
				r.readerKey = searchKey(r.reader)
			}
			r.hit = strings.Contains(r.feedKey, query) || strings.Contains(r.readerKey, query)
		}
		return searchIndex{query: query, rows: rows}, nil
	}
}

func (s *shell) searchChanged(text string) {
	s.stopSearch()
	query := searchKey(strings.TrimSpace(text))
	if len(s.items) < 1000 || query == "" {
		s.update(false)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.index.cancel = cancel
	s.updateFlagActions()
	s.total.SetText("Searching...")
	backgroundTask(ctx, s.searchWork(query), func(index searchIndex, _ error) {
		cancel()
		s.index = index
		s.update(false)
	})
}

func (s *shell) searchRows(query string) []indexedStory {
	s.stopSearch()
	if query == "" {
		return nil
	}
	if s.index.query != query || len(s.index.rows) != len(s.items) {
		s.index, _ = s.searchWork(query)(context.Background())
	}
	return s.index.rows
}
