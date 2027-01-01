package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

// A completed unlimited import can stop at its previous first article on
// reconnect. A partial import must keep going even across cached pages.
type historyDownload struct {
	limit              store.HistoryLimit
	cutoff             int64
	head, stopAt, next string
	started, reconcile bool
	seen, cursors      map[string]bool
	read               int
	failed             bool
	buffer             []store.Article
}

func newDownload(limit store.HistoryLimit) *historyDownload {
	return &historyDownload{limit: limit, cutoff: limit.Cutoff(time.Now()), seen: make(map[string]bool), cursors: make(map[string]bool)}
}

type page struct {
	items        []store.Article
	next         string
	missingFlags bool
}

func (d *historyDownload) fetch(ctx context.Context, client *freshrss.Client) (page, error) {
	n := 100
	if d.limit.Count > 0 {
		n = min(n, d.limit.Count-d.read)
	}
	// Show the mixed first page immediately. Counted continuations can skip
	// unread and starred items, which the final flag pass retrieves separately.
	readOnly := d.limit.Count > 0 && d.next != ""
	data, err := client.ReadingListPage(ctx, n, d.next, d.cutoff, readOnly)
	if err != nil {
		return page{}, err
	}
	if data.Continuation != "" && (data.Continuation == d.next || d.cursors[data.Continuation]) {
		return page{}, errors.New("FreshRSS repeated a page")
	}
	p := page{next: data.Continuation}
	unique := make(map[string]bool)
	var fresh []freshrss.Item
	for _, item := range data.Items {
		if !d.seen[item.ID] && !unique[item.ID] {
			unique[item.ID] = true
			if item.Categories == nil {
				// A first import can display an unclassified article as unread.
				// Refreshing existing flags needs authoritative categories.
				p.missingFlags = true
			}
			fresh = append(fresh, item)
		}
	}
	p.items = cacheItems(fresh)
	if len(p.items) == 0 && p.next != "" {
		return page{}, errors.New("FreshRSS reading list did not advance")
	}
	return p, nil
}

// Advance only after SQLite has committed the page, so Retry uses the same cursor.
func (d *historyDownload) advance(p page) {
	d.started = true
	d.cursors[d.next] = true
	d.next = p.next
	for _, a := range p.items {
		if d.head == "" {
			d.head = a.ID
		}
		d.seen[a.ID] = true
		if a.Read && !a.Starred {
			d.read++
		}
		if a.ID == d.stopAt || d.limit.Count > 0 && d.read >= d.limit.Count {
			d.next = ""
		}
	}
}

func (c *session) historyFailed() bool {
	return c.download != nil && c.download.failed
}

func (s *shell) downloadPage(c *session) {
	d := c.download
	c.busy = true
	s.refresh.DefaultAction().SetEnabled(false)
	s.setStatus(fmt.Sprintf("Downloading articles... %d received", len(d.seen)), true)
	background(c.ctx, func(ctx context.Context) (page, error) {
		p, err := d.fetch(ctx, c.client)
		if err == nil {
			err = s.db.Append(ctx, c.account, p.items)
		}
		return p, err
	}, func(p page, err error) {
		c.busy = false
		if c.download != d {
			// A new setting superseded this page while it was in flight.
			s.runNext()
			return
		}
		if err != nil {
			if errors.Is(err, freshrss.ErrAuth) {
				c.syncFailure = err
				s.stopExpiredRequests(err)
			} else {
				d.failed = true
			}
		} else {
			d.advance(p)
			d.buffer = append(d.buffer, p.items...)
		}
		// Avoid rebuilding the whole Qt timeline for every hundred rows.
		if len(d.buffer) > 0 && (err != nil || d.next == "" || len(d.buffer) >= max(500, len(s.items)/2)) {
			s.load(mergePage(s.items, articles(c.subs, d.buffer)))
			d.buffer = nil
		}
		s.runNext()
	})
}

func (s *shell) finishDownload(c *session) {
	d := c.download
	c.download = nil
	if d.limit == (store.HistoryLimit{}) {
		c.fullHead = d.head
		if !d.reconcile {
			s.refreshArticleLabels()
			s.runNext()
			return
		}
	}
	// Continuations preserve existing rows, so older cached flags may be
	// stale even when the import ran to the end. Limited imports also need
	// unread and starred items from outside the retention window.
	s.startSync(true)
}
