package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/reader"
	"waraq/internal/store"
)

type page struct {
	items []store.Article
	next  string
}

type session struct {
	ctx                     context.Context
	cancel                  context.CancelFunc
	client                  *freshrss.Client
	endpoint, user          string
	subs                    []freshrss.Subscription
	account                 int64
	imageFeeds, readerFeeds map[string]bool
	initial                 store.Library
	unsaved                 bool
	next                    string
	pending                 []store.Edit
	busy, more              bool
	failure                 error
	syncing                 *refresh
	syncFailure             error
}

func fetchPage(ctx context.Context, client *freshrss.Client, cursor string) (page, error) {
	data, err := client.ReadingList(ctx, 100, cursor)
	if err != nil {
		return page{}, err
	}
	if cursor != "" && data.Continuation == cursor {
		return page{}, errors.New("FreshRSS repeated the same page")
	}
	return page{items: cacheItems(data.Items), next: data.Continuation}, nil
}

func cacheItems(items []freshrss.Item) []store.Article {
	result := make([]store.Article, 0, len(items))
	for _, entry := range items {
		result = append(result, store.Article{
			ID: entry.ID, Title: entry.Title, Author: entry.Author, FeedID: entry.FeedID, Feed: entry.FeedTitle,
			HTML: entry.HTML, Text: reader.Text(entry.HTML), URL: entry.URL,
			Published: entry.Published, Read: slices.Contains(entry.Categories, freshrss.Read),
			Starred: slices.Contains(entry.Categories, freshrss.Starred),
		})
	}
	return result
}

func articles(subs []freshrss.Subscription, rows []store.Article) []article {
	feeds := make(map[string]freshrss.Subscription, len(subs))
	for _, sub := range subs {
		feeds[sub.ID] = sub
	}
	items := make([]article, 0, len(rows))
	for _, row := range rows {
		sub := feeds[row.FeedID]
		if sub.Title == "" {
			sub.Title = row.Feed
		}
		items = append(items, article{
			id: row.ID, name: row.Title, author: row.Author, feedID: row.FeedID, feed: sub.Title, folder: sub.Folder,
			positions: row.Positions, readerHTML: row.ReaderHTML, readerText: strings.ToLower(row.ReaderText),
			html: row.HTML, text: row.Text, original: row.URL, published: time.Unix(row.Published, 0),
			read: row.Read, starred: row.Starred,
		})
	}
	return items
}

func (s *shell) connected(next *session) {
	// Restore reading positions only after Qt knows the viewport sizes.
	s.Show()
	retrySync := false
	if s.session != nil && s.session.client != nil {
		retrySync = errors.Is(s.session.syncFailure, freshrss.ErrAuth)
		// Reauthentication is restricted to this same server and username.
		s.session.client = next.client
		s.session.failure = nil
		s.session.syncFailure = nil
		s.session.unsaved = next.unsaved
		s.loadFeedIcons()
	} else {
		lib := next.initial
		next.initial = store.Library{}
		if s.session != nil && s.session.account == lib.ID {
			lib.View = s.currentView()
		} else {
			s.history = readingHistory{}
			s.clearSearches()
			s.bulk.stack = nil
		}
		if s.session != nil {
			s.session.cancel()
		}
		next.ctx, next.cancel = context.WithCancel(context.Background())
		next.account, next.endpoint, next.user = lib.ID, lib.Endpoint, lib.User
		next.subs, next.pending = lib.Subscriptions, lib.Pending
		next.imageFeeds, next.readerFeeds = lib.ImageFeeds, lib.ReaderFeeds
		s.session = next
		s.account.DefaultAction().SetIcon(qt.QIcon_FromTheme("network-disconnect"))
		s.account.DefaultAction().SetText("Disconnect")
		// Settle the offline controls before measuring saved reading positions.
		if next.client == nil {
			s.offlineStatus(len(lib.Articles))
			s.fitToolbar()
			s.Layout().Activate()
		}
		s.resetLibrary(next.subs, articles(next.subs, lib.Articles), lib.View)
		if next.client == nil {
			return
		}
	}
	if s.session.client != nil {
		s.fitToolbar()
		s.refresh.DefaultAction().SetIcon(qt.QIcon_FromTheme("document-open-recent"))
		s.setRefreshCommand("Load older articles", "Load older articles (Ctrl+R)")
		s.syncTimer.Start(int((15 * time.Minute).Milliseconds()))
		s.checkUpdates(false)
	}
	if retrySync {
		s.syncNow()
		return
	}
	s.runNext()
}

// A continuation may overlap the last page. Keep all existing edits.
func mergePage(items, older []article) []article {
	// A continuation can include backdated articles. Use the same order as
	// SQLite without sorting through the active selection's backing slice.
	items = slices.Clone(items)
	seen := make(map[string]bool, len(items)+len(older))
	for _, a := range items {
		seen[a.id] = true
	}
	for _, a := range older {
		if !seen[a.id] {
			items = append(items, a)
			seen[a.id] = true
		}
	}
	slices.SortFunc(items, func(a, b article) int {
		if byDate := b.published.Compare(a.published); byDate != 0 {
			return byDate
		}
		return strings.Compare(b.id, a.id)
	})
	return items
}

func (c *session) canLoadRemote() bool {
	return c.client != nil && !errors.Is(c.failure, freshrss.ErrAuth) && !errors.Is(c.syncFailure, freshrss.ErrAuth)
}

func (s *shell) stopExpiredRequests(err error) {
	if !errors.Is(err, freshrss.ErrAuth) {
		return
	}
	s.cancelFeedIcons()
	s.full.page.stop()
	s.readerActions()
	p := &s.pictures.page
	if p.cancel != nil && p.remote {
		p.stop()
		s.imageActions()
	}
}

func (s *shell) cancelRequests() {
	s.stopUpdateCheck()
	s.cancelFeedIcons()
	s.full.page.stop()
	s.pictures.page.stop()
	if s.session != nil {
		s.session.cancel()
	}
	if s.signIn.cancel != nil {
		s.signIn.cancel()
	}
}

func (s *shell) accountAction() {
	if s.session == nil {
		s.showLogin()
		return
	}
	if !s.saveView(true) {
		return
	}
	s.cancelRequests()
	s.session = nil
	s.history = readingHistory{}
	s.clearSearches()
	s.bulk.stack = nil
	s.syncTimer.Stop()
	s.fitToolbar()
	s.syncButton.DefaultAction().SetEnabled(false)
	s.syncButton.DefaultAction().SetText("Sync now")
	s.refresh.DefaultAction().SetIcon(s.symbol("view-refresh"))
	s.account.DefaultAction().SetIcon(qt.QIcon_FromTheme("network-connect"))
	s.account.DefaultAction().SetText("Connect to FreshRSS")
	s.resetLibrary(nil, nil, store.View{})
	s.Hide()
	s.showLogin()
}

func (s *shell) enqueue(edits []store.Edit, changed map[string]bool) {
	c := s.session
	// A failed page fetch should not block an unrelated online edit.
	if c.more && c.failure != nil && len(c.pending) == 0 && !errors.Is(c.failure, freshrss.ErrAuth) {
		c.more = false
		c.failure = nil
	}
	if c.client == nil {
		// With no writes in flight only the latest desired value matters.
		c.pending = slices.DeleteFunc(c.pending, func(e store.Edit) bool { return changed[e.ID] && e.Flag == edits[0].Flag })
	}
	if c.syncing != nil {
		c.syncing.edits = append(c.syncing.edits, edits...)
	}
	c.pending = append(c.pending, edits...)
	s.runNext()
}

func (s *shell) loadOrRetry() {
	c := s.session
	if c.client == nil || errors.Is(c.failure, freshrss.ErrAuth) {
		s.showLogin()
		return
	}
	if c.failure == nil {
		c.more = true
	}
	c.failure = nil
	s.runNext()
}

func (s *shell) offlineStatus(count int) {
	pending := len(s.session.pending)
	if pending > 0 {
		s.setStatus("Offline. Changes saved locally. Reconnect to sync.", true)
	} else {
		s.setStatus(fmt.Sprintf("Offline  /  %d cached", count), false)
	}
	s.refresh.DefaultAction().SetIcon(qt.QIcon_FromTheme("network-connect"))
	s.setRefreshCommand("Reconnect", "Sign in to update FreshRSS (Ctrl+R)")
	s.refresh.DefaultAction().SetEnabled(true)
}

func (s *shell) setRefreshCommand(text, tip string) {
	action := s.refresh.DefaultAction()
	action.SetText(text)
	action.SetToolTip(tip)
}

// Serialize writes so rapid toggles reach the server in order. A failure
// leaves the latest desired flag in SQLite for retry.
func (s *shell) runNext() {
	s.readerActions()
	c := s.session
	if c.client == nil {
		s.offlineStatus(len(s.items))
		return
	}
	s.syncButton.DefaultAction().SetEnabled(false)
	if c.busy || c.failure != nil || (c.syncing != nil && c.syncing.saving) {
		return
	}
	if errors.Is(c.syncFailure, freshrss.ErrAuth) {
		c.failure = c.syncFailure
		s.setStatus("Session expired.", true)
		s.setRefreshCommand("Sign in again", "Sign in again (Ctrl+R)")
		s.refresh.DefaultAction().SetEnabled(true)
		return
	}
	write := len(c.pending) > 0
	if !write && !c.more {
		if c.syncing != nil {
			s.setStatus("Syncing...", true)
			s.refresh.DefaultAction().SetEnabled(false)
			return
		}
		s.syncButton.DefaultAction().SetEnabled(true)
		s.syncButton.DefaultAction().SetText("Sync now")
		if c.syncFailure != nil {
			s.setStatus("Sync failed. Cached articles available.", true)
			s.syncButton.DefaultAction().SetText("Retry sync")
		} else if c.unsaved {
			s.setStatus("Keyring unavailable. Signed in for this session only.", true)
		} else {
			s.setStatus(fmt.Sprintf("FreshRSS  /  %d loaded", len(s.items)), false)
		}
		s.refresh.DefaultAction().SetEnabled(c.next != "")
		if c.next == "" {
			s.setRefreshCommand("All articles loaded", "All articles loaded")
		} else {
			s.setRefreshCommand("Load older articles", "Load older articles (Ctrl+R)")
		}
		return
	}
	c.busy = true
	s.refresh.DefaultAction().SetEnabled(false)
	var action store.Edit
	if write {
		action = c.pending[0]
		s.setStatus("Saving changes...", true)
	} else {
		s.setStatus("Loading older articles...", true)
	}
	background(c.ctx, func(ctx context.Context) (page, error) {
		if write {
			if err := c.client.SetFlag(ctx, action.ID, action.Flag, action.Value); err != nil {
				return page{}, err
			}
			return page{}, s.db.Acknowledge(ctx, c.account, action.Revision)
		}
		p, err := fetchPage(ctx, c.client, c.next)
		if err == nil {
			err = s.db.Append(ctx, c.account, p.items)
		}
		return p, err
	}, func(p page, err error) {
		c.busy = false
		if err != nil {
			c.failure = err
			s.stopExpiredRequests(err)
			if !write && len(c.pending) > 0 && !errors.Is(err, freshrss.ErrAuth) {
				c.more = false
				c.failure = nil
				s.runNext()
				return
			}
			s.refresh.DefaultAction().SetEnabled(c.syncing == nil)
			s.syncButton.DefaultAction().SetEnabled(c.syncing == nil && !errors.Is(err, freshrss.ErrAuth))
			if errors.Is(err, freshrss.ErrAuth) {
				s.setStatus("Session expired.", true)
				s.setRefreshCommand("Sign in again", "Sign in again (Ctrl+R)")
			} else if write {
				s.setStatus("Saved locally. Upload failed.", true)
				s.setRefreshCommand("Retry", "Retry uploading changes (Ctrl+R)")
			} else {
				s.setStatus("Could not load articles.", true)
				s.setRefreshCommand("Retry", "Retry loading older articles (Ctrl+R)")
			}
			return
		}
		if write {
			c.pending = c.pending[1:]
		} else {
			c.more = false
			c.next = p.next
			s.load(mergePage(s.items, articles(c.subs, p.items)))
		}
		s.runNext()
	})
}
