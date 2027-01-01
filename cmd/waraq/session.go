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

type session struct {
	ctx                     context.Context
	cancel                  context.CancelFunc
	client                  *freshrss.Client
	endpoint, user          string
	subs                    []freshrss.Subscription
	account                 int64
	imageFeeds, readerFeeds map[string]bool
	autoReaderFeeds         map[string]bool
	mutedFeeds              map[string]bool
	autoReader              automaticReader
	initial                 store.Library
	unsaved                 bool
	download                *historyDownload
	fullHead                string
	lastSync                int64
	pending                 []store.Edit
	busy                    bool
	failure                 error
	syncing                 *refresh
	editing                 bool
	syncFailure             error
	reauthTried             bool
}

func cacheItems(items []freshrss.Item) []store.Article {
	result := make([]store.Article, 0, len(items))
	for _, entry := range items {
		result = append(result, store.Article{
			ID: entry.ID, Title: entry.Title, Author: entry.Author, FeedID: entry.FeedID, Feed: entry.FeedTitle,
			HTML: entry.HTML, Text: reader.Text(entry.HTML), URL: entry.URL,
			Enclosures: encodeArticleEnclosures(entry.Enclosures),
			Published:  entry.Published, Read: slices.Contains(entry.Categories, freshrss.Read),
			Starred: slices.Contains(entry.Categories, freshrss.Starred), MissingFlags: entry.Categories == nil,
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
			html: row.HTML, text: row.Text, original: row.URL, websiteURL: sub.WebsiteURL, published: time.Unix(row.Published, 0),
			enclosures: row.Enclosures,
			read:       row.Read, starred: row.Starred,
		})
	}
	return items
}

func (s *shell) connected(next *session) {
	// Restore reading positions only after Qt knows the viewport sizes.
	s.Show()
	s.subscribe.DefaultAction().SetEnabled(next.client != nil)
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
		same := s.session != nil && s.session.account == lib.ID
		if same {
			lib.View = s.currentView()
		} else {
			s.later = map[string]bool{}
			for _, a := range lib.Articles {
				if a.Later {
					s.later[a.ID] = true
				}
			}
			s.autoConnect.SetEnabled(lib.ID != 0)
			s.autoConnect.SetChecked(lib.View.AutoConnect)
			s.readingPreferences(lib.View, lib.ID != 0)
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
		next.fullHead = lib.View.FullHistoryHead
		next.lastSync = lib.View.LastSync
		next.imageFeeds, next.readerFeeds = lib.ImageFeeds, lib.ReaderFeeds
		next.autoReaderFeeds = lib.View.AutoReaderFeeds
		next.mutedFeeds = lib.View.MutedFeeds
		s.resetTimelineThumbnails()
		s.session = next
		s.resetArticleLabels(lib.Labels)
		s.applySyncPreferences(lib.View.SyncMinutes, lib.View.NotificationMin)
		s.account.DefaultAction().SetIcon(qt.QIcon_FromTheme("network-disconnect"))
		s.account.DefaultAction().SetText("Disconnect")
		// Settle the offline controls before measuring saved reading positions.
		if next.client == nil {
			s.offlineStatus(len(lib.Articles))
			s.pendingStatus()
			s.fitToolbar()
			s.Layout().Activate()
		}
		items := articles(next.subs, lib.Articles)
		if same && next.client != nil {
			s.pictures.page.stop()
			// A reconnect is a refresh. Rebuilding the document here would
			// discard Find, the selection and the reader's scroll anchor.
			s.queueAutomaticReader(lib.Articles)
			s.refreshTree(next.subs)
			s.load(items)
		} else {
			s.resetLibrary(next.subs, items, lib.View)
		}
		if next.client == nil {
			return
		}
	}
	if s.session.client != nil {
		p := &s.pictures.page
		if p.cancel == nil && len(p.loaded) < len(p.urls) {
			s.loadImages(s.session.imageFeeds[p.feed])
		} else {
			s.imageActions()
		}
		s.fitToolbar()
		s.refresh.DefaultAction().SetIcon(s.symbol("view-refresh"))
		s.refresh.DefaultAction().SetEnabled(false)
		s.setRefreshCommand("Reconnect", "Reconnect or retry (Ctrl+R)")
		s.updateSyncTimer()
		s.checkUpdates(false)
		if s.session.download == nil {
			s.refreshArticleLabels()
		}
		s.runAutomaticReader()
		s.showRequestedSubscription()
	}
	if retrySync && s.session.download == nil {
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
	s.subscribe.DefaultAction().SetEnabled(false)
	s.cancelFeedIcons()
	s.stopPreparation()
	s.stopAutomaticReader()
	s.full.page.stop()
	s.readerActions()
	p := &s.pictures.page
	if p.cancel != nil && p.remote {
		p.stop()
		s.imageActions()
	}
}

func (s *shell) cancelRequests() {
	s.stopPreparation()
	s.stopAutomaticReader()
	s.stopSearch()
	s.stopReconnect()
	s.uploadTimer.Stop()
	s.stopUpdateCheck()
	s.cancelFeedIcons()
	s.resetTimelineThumbnails()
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
	s.later = nil
	s.session = nil
	s.resetArticleLabels(nil)
	s.subscribe.DefaultAction().SetEnabled(false)
	s.pendingStatus()
	s.autoConnect.SetChecked(false)
	s.autoConnect.SetEnabled(false)
	s.readingPreferences(store.View{}, false)
	s.applySyncPreferences(0, 0)
	s.history = readingHistory{}
	s.clearSearches()
	s.bulk.stack = nil
	s.fitToolbar()
	s.syncButton.DefaultAction().SetEnabled(false)
	s.syncButton.DefaultAction().SetText("Sync now")
	s.refresh.DefaultAction().SetIcon(s.symbol("view-refresh"))
	s.account.DefaultAction().SetIcon(qt.QIcon_FromTheme("network-connect"))
	s.account.DefaultAction().SetText("Connect to FreshRSS")
	s.setStatus("Disconnected from FreshRSS.", false)
	s.resetLibrary(nil, nil, store.View{})
	s.Hide()
	s.showLogin()
}

func (s *shell) enqueue(edits []store.Edit, changed map[string]bool) {
	c := s.session
	// SQLite keeps one intent per article and flag. A reversal can cancel
	// an unsent intent, but still needs to protect the local view on refresh.
	c.pending = slices.DeleteFunc(c.pending, func(e store.Edit) bool {
		return changed[e.ID] && e.Flag == edits[0].Flag
	})
	if c.syncing != nil {
		c.syncing.edits = append(c.syncing.edits, edits...)
	}
	for _, edit := range edits {
		if edit.Revision != 0 {
			c.pending = append(c.pending, edit)
		}
	}
	s.runNext()
}

func (s *shell) loadOrRetry() {
	c := s.session
	if !c.canLoadRemote() {
		s.showLogin()
		return
	}
	if c.historyFailed() {
		c.download.failed = false
	}
	c.failure = nil
	s.runNext()
}

func (s *shell) offlineStatus(count int) {
	switch {
	case s.stopConnect != nil:
		s.setStatus("Reconnecting to FreshRSS. "+s.cachedReading(), true)
	case s.retryConnect.IsActive():
		when := time.Now().Add(time.Duration(s.retryConnect.RemainingTime()) * time.Millisecond)
		s.setStatus("Offline. Next reconnect at "+when.Format("15:04:05")+". "+s.cachedReading(), true)
	case len(s.session.pending) > 0:
		s.setStatus("Offline. Changes saved locally. Reconnect to sync. "+s.cachedReading(), true)
	default:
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

// Uploads are serialized in revision order. A waiting edit must not block
// downloads, and neither a manual refresh nor a reconnect skips the delay.
func (s *shell) runNext() {
	s.uploadTimer.Stop()
	c := s.session
	if c == nil || c.ctx.Err() != nil {
		return
	}
	s.readerActions()
	s.pendingStatus()
	if c.client == nil {
		s.offlineStatus(len(s.items))
		return
	}
	s.syncButton.DefaultAction().SetEnabled(false)
	if c.editing || c.busy || (c.syncing != nil && c.syncing.saving) {
		return
	}
	if !c.canLoadRemote() {
		// A refresh and an upload can overlap. Wait for both before replacing
		// the client so their results belong to the same sign-in.
		if c.syncing == nil {
			if errors.Is(c.syncFailure, freshrss.ErrAuth) {
				c.failure = c.syncFailure
			}
			s.reconnectSaved()
			if s.stopConnect == nil {
				s.setStatus("Session expired. Sign in again. "+s.cachedReading(), true)
				s.setRefreshCommand("Sign in again", "Sign in again (Ctrl+R)")
				s.refresh.DefaultAction().SetEnabled(true)
			}
		}
		return
	}
	if c.failure != nil {
		return
	}
	if len(c.pending) > 0 {
		wait := c.pending[0].UploadAt - time.Now().UnixMilli()
		if wait <= 0 {
			s.upload(c, c.pending[0])
			return
		}
		s.uploadTimer.Start(int(min(wait, time.Minute.Milliseconds())))
	}
	if c.syncing != nil {
		s.setStatus("Syncing...", true)
		s.refresh.DefaultAction().SetEnabled(false)
		return
	}
	if c.download != nil {
		switch {
		case c.historyFailed():
			s.setStatus("Could not download article history. Retry to resume. "+s.cachedReading(), true)
			s.setRefreshCommand("Retry", "Retry downloading articles (Ctrl+R)")
			s.refresh.DefaultAction().SetEnabled(true)
		case c.download.started && c.download.next == "":
			c.lastSync = time.Now().Unix()
			s.finishDownload(c)
		default:
			s.downloadPage(c)
		}
		return
	}
	s.syncButton.DefaultAction().SetEnabled(true)
	s.syncButton.DefaultAction().SetText("Sync now")
	if c.syncFailure == nil {
		c.reauthTried = false
	}
	if c.syncFailure != nil {
		message := "Sync failed. " + s.cachedReading() + " Choose Retry sync to try again."
		if s.syncMinutes != manualSync && s.syncTimer.IsActive() {
			message = "Sync failed. " + s.cachedReading() + " Retry now or wait for the next automatic refresh."
		}
		s.setStatus(message, true)
		s.syncButton.DefaultAction().SetText("Retry sync")
	} else if len(c.pending) > 0 {
		s.pendingStatus()
	} else if c.unsaved {
		s.setStatus("Keyring unavailable. Signed in for this session only.", true)
	} else {
		s.setStatus(fmt.Sprintf("FreshRSS  /  %d loaded", len(s.items)), false)
	}
	s.refresh.DefaultAction().SetEnabled(false)
	s.setRefreshCommand("Reconnect", "Reconnect or retry (Ctrl+R)")
}

func (s *shell) upload(c *session, action store.Edit) {
	c.busy = true
	c.pending[0].Cancelable = false
	s.refresh.DefaultAction().SetEnabled(false)
	s.setStatus("Syncing changes...", true)
	client := c.client
	background(c.ctx, func(ctx context.Context) (struct{}, error) {
		claimed, err := s.db.Claim(ctx, c.account, action.Revision)
		if err != nil || !claimed {
			return struct{}{}, err
		}
		if err := client.SetFlag(ctx, action.ID, action.Flag, action.Value); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, s.db.Acknowledge(ctx, c.account, action.Revision)
	}, func(_ struct{}, err error) {
		c.busy = false
		if err != nil {
			c.failure = err
			s.stopExpiredRequests(err)
			if !c.canLoadRemote() {
				s.runNext()
				return
			}
			s.refresh.DefaultAction().SetEnabled(c.syncing == nil)
			s.syncButton.DefaultAction().SetEnabled(c.syncing == nil)
			s.setStatus("Saved locally. Upload failed.", true)
			s.setRefreshCommand("Retry", "Retry uploading changes (Ctrl+R)")
			return
		}
		// A later edit may have replaced this revision during the request.
		if len(c.pending) > 0 && c.pending[0].Revision == action.Revision {
			c.pending = c.pending[1:]
		}
		s.runNext()
	})
}
