package main

import (
	"context"
	"errors"
	"slices"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

// Retain edits until the entire refresh finishes, even after FreshRSS has
// acknowledged them and they have left the durable upload queue.
type refresh struct {
	edits     []store.Edit
	saving    bool
	resume    bool
	announce  bool
	flagsOnly bool
}

type flags struct{ read, starred bool }

func fetchChanges(ctx context.Context, client *freshrss.Client, known map[string]flags, limit store.HistoryLimit, subs []freshrss.Subscription, flagsOnly bool) (store.Library, error) {
	result := store.Library{Subscriptions: subs}
	d := newDownload(limit)
	if !flagsOnly {
		var err error
		result.Subscriptions, err = client.Subscriptions(ctx)
		if err != nil {
			return result, err
		}
		// Catch up across page boundaries after a burst of new articles.
		for {
			p, err := d.fetch(ctx, client)
			if err != nil {
				return store.Library{}, err
			}
			if p.missingFlags {
				return store.Library{}, errors.New("missing FreshRSS article flags")
			}
			d.advance(p)
			result.Articles = append(result.Articles, p.items...)
			overlap := slices.ContainsFunc(p.items, func(a store.Article) bool { _, ok := known[a.ID]; return ok })
			if overlap || d.next == "" {
				break
			}
		}
	}
	received := d.seen
	unread, starred, err := client.FlagIDs(ctx)
	if err != nil {
		return store.Library{}, err
	}
	// A missing ID may mean a truncated list. Verify differences against
	// actual item categories, and leave removed or omitted items untouched.
	var ids []string
	for id, local := range known {
		if !received[id] && ((!local.read) != unread[id] || local.starred != starred[id]) {
			ids = append(ids, id)
		}
	}
	for id := range unread {
		if _, ok := known[id]; !ok && !received[id] {
			ids = append(ids, id)
		}
	}
	for id := range starred {
		if _, ok := known[id]; !ok && !received[id] && !unread[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	items, err := client.Items(ctx, ids)
	if err != nil {
		return store.Library{}, err
	}
	result.Articles = append(result.Articles, cacheItems(items)...)
	return result, nil
}

func (r *refresh) protect(rows []store.Article) {
	if len(r.edits) == 0 {
		return
	}
	byID := make(map[string]*store.Article, len(rows))
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
	}
	for _, e := range r.edits {
		if a := byID[e.ID]; a != nil {
			if e.Flag == freshrss.Read {
				a.Read = e.Value
			} else {
				a.Starred = e.Value
			}
		}
	}
}

func (s *shell) syncNow() {
	if c := s.session; c != nil && c.download != nil {
		if (c.historyFailed() || c.failure != nil) && c.canLoadRemote() {
			s.loadOrRetry()
		}
		return
	}
	s.startSync(false)
}

func (s *shell) startSync(flagsOnly bool) {
	c := s.session
	if c == nil || c.editing || c.client == nil || c.ctx.Err() != nil || c.syncing != nil || errors.Is(c.failure, freshrss.ErrAuth) {
		return
	}
	// Include pending writes even if their retries complete before the pull.
	r := &refresh{edits: slices.Clone(c.pending), announce: !flagsOnly && s.notify.IsChecked(), flagsOnly: flagsOnly}
	c.failure = nil
	c.syncing = r
	c.syncFailure = nil
	s.runNext()
	known := make(map[string]flags, len(s.items))
	for _, a := range s.items {
		known[a.id] = flags{a.read, a.starred}
	}
	client, limit, subs := c.client, s.historyLimit, c.subs
	backgroundTask(c.ctx, func(ctx context.Context) (store.Library, error) {
		return fetchChanges(ctx, client, known, limit, subs, flagsOnly)
	}, func(changes store.Library, err error) {
		if err != nil {
			s.finishSync(store.Library{}, err)
			return
		}
		// New edits still commit locally during the SQLite merge. Defer their
		// uploads until the merge has seen their pending rows.
		r.saving = true
		protected := slices.Clone(r.edits)
		background(c.ctx, func(ctx context.Context) (store.Library, error) {
			return s.db.Refresh(ctx, c.account, changes.Subscriptions, changes.Articles, protected...)
		}, s.finishSync)
	})
}

func (s *shell) finishSync(lib store.Library, err error) {
	c := s.session
	r := c.syncing
	c.syncing = nil
	c.syncFailure = err
	s.stopExpiredRequests(err)
	if err == nil {
		if !r.flagsOnly {
			c.lastSync = time.Now().Unix()
			s.updateConnectionDetails()
		}
		r.protect(lib.Articles)
		if r.announce && !r.resume && s.notify.IsChecked() {
			s.notifyArrivals(lib.Articles)
		}
		if !slices.Equal(c.subs, lib.Subscriptions) {
			c.subs = lib.Subscriptions
			s.refreshTree(c.subs)
		}
		if !r.flagsOnly {
			s.queueAutomaticReader(lib.Articles)
		}
		s.load(articles(c.subs, lib.Articles))
		s.runAutomaticReader()
		s.refreshArticleLabels()
		if r.resume && c.download == nil {
			c.download = newDownload(s.historyLimit)
			c.download.reconcile = true
		}
	}
	if c.failure != nil {
		s.refresh.DefaultAction().SetEnabled(true)
		return
	}
	s.runNext()
}

// Only preserve navigation within this account. The selected feed and the
// first visible row can differ when browsing a long subscription list.
func (s *shell) refreshTree(subs []freshrss.Subscription) {
	active := s.filters[s.active].key
	offset := s.tree.VerticalScrollBar().Value()
	top := ""
	if node := s.tree.ItemAt2(0, 0); node != nil && node.Type() >= filterType {
		top = s.filters[node.Type()-filterType].key
	}
	collapsed := make(map[string]bool)
	for _, f := range s.filters {
		if f.node.ChildCount() > 0 && !f.node.IsExpanded() {
			collapsed[f.key] = true
		}
	}

	s.populateTree(subs)
	s.selectScope(active)
	var anchor *qt.QTreeWidgetItem
	for _, f := range s.filters {
		if collapsed[f.key] {
			f.node.SetExpanded(false)
		}
		if f.key == top {
			anchor = f.node
		}
	}
	s.tree.DoItemsLayout()
	if anchor != nil && (anchor.Parent() == nil || anchor.Parent().IsExpanded()) {
		s.tree.ScrollToItem2(anchor, qt.QAbstractItemView__PositionAtTop)
	} else {
		s.tree.VerticalScrollBar().SetValue(offset)
	}
}
