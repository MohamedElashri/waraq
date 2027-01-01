package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/publicweb"
	"waraq/internal/reader"
	"waraq/internal/store"
)

type automaticReaderTarget struct{ id, feed, url string }

type automaticReader struct {
	queue         []automaticReaderTarget
	cancel        context.CancelFunc
	saved, failed int
}

func (s *shell) automaticReaderAction(menu *qt.QMenu, key string) {
	c := s.session
	sub, found := s.subscriptionForKey(key)
	if !found {
		return
	}
	a := menu.AddActionWithText("Download Full Text Automatically")
	a.SetCheckable(true)
	a.SetChecked(c.autoReaderFeeds[sub.ID])
	a.SetEnabled(s.db != nil && c.account != 0)
	a.OnTriggered(func() {
		allow := !c.autoReaderFeeds[sub.ID]
		apply := func() { s.setAutomaticReader(c, key, allow) }
		if allow {
			s.confirmAction("Offline Reading", "Download full text for new articles in "+sub.Title+"?",
				"After sync, Waraq will contact publishers to download article text for offline reading. Publishers can see your IP address. Images are skipped.",
				"Download Automatically", apply)
		} else {
			apply()
		}
	})
}

func (s *shell) setAutomaticReader(c *session, key string, allow bool) {
	sub, found := s.subscriptionForKey(key)
	if c != s.session || !found || s.db == nil || c.account == 0 {
		return
	}
	previous := c.autoReaderFeeds
	c.autoReaderFeeds = maps.Clone(previous)
	if allow {
		if c.autoReaderFeeds == nil {
			c.autoReaderFeeds = make(map[string]bool)
		}
		c.autoReaderFeeds[sub.ID] = true
	} else {
		delete(c.autoReaderFeeds, sub.ID)
	}
	view := s.currentView()
	view.Changes = nil
	if err := s.db.SaveView(c.account, view, false); err != nil {
		c.autoReaderFeeds = previous
		s.StatusBar().ShowMessage2("Could not save this feed's offline reading preference.", 5000)
		return
	}
	if !allow && len(c.autoReader.queue) != 0 && c.autoReader.queue[0].feed == sub.ID {
		s.stopAutomaticReader()
		s.runAutomaticReader()
	}
}

// Only queue articles newly added by a normal refresh. Backfilling article
// history or enabling this preference never starts a download of old stories.
func (s *shell) queueAutomaticReader(rows []store.Article) {
	c := s.session
	if len(c.autoReaderFeeds) == 0 {
		return
	}
	known := make(map[string]bool, len(s.items))
	for _, a := range s.items {
		known[a.id] = true
	}
	for _, row := range rows {
		if !known[row.ID] && c.autoReaderFeeds[row.FeedID] && row.ReaderHTML == "" && publicweb.AllowedURL(row.URL) {
			c.autoReader.queue = append(c.autoReader.queue, automaticReaderTarget{row.ID, row.FeedID, row.URL})
		}
	}
}

func (s *shell) stopAutomaticReader() {
	if c := s.session; c != nil && c.autoReader.cancel != nil {
		c.autoReader.cancel()
		c.autoReader.cancel = nil
	}
}

func (s *shell) runAutomaticReader() {
	c := s.session
	if c == nil || s.db == nil || c.ctx == nil || c.ctx.Err() != nil || !c.canLoadRemote() || s.full.batch != nil || c.autoReader.cancel != nil {
		return
	}
	b := &c.autoReader
	for len(b.queue) > 0 {
		target := b.queue[0]
		_, subscribed := s.subscriptionForKey("feed:" + target.feed)
		if !subscribed || !c.autoReaderFeeds[target.feed] || !slices.ContainsFunc(s.items, func(a article) bool {
			return a.id == target.id && a.feedID == target.feed && a.original == target.url && a.readerHTML == ""
		}) {
			b.queue = b.queue[1:]
			continue
		}
		ctx, cancel := context.WithCancel(c.ctx)
		b.cancel = cancel
		db, account, fetch := s.db, c.account, s.full.fetch
		background(ctx, func(ctx context.Context) (reader.Content, error) {
			return extractPage(ctx, db, account, target.id, target.url, fetch)
		}, func(content reader.Content, err error) {
			s.stopAutomaticReader()
			b.queue = b.queue[1:]
			if err != nil {
				b.failed++
			} else if s.applyOfflineText(target.id, target.url, content) {
				b.saved++
			}
			s.runAutomaticReader()
		})
		return
	}
	b.queue = nil
	if b.saved > 0 || b.failed > 0 {
		s.update(true)
		if s.StatusBar().CurrentMessage() == "" {
			message := fmt.Sprintf("Full text saved for %d new articles.", b.saved)
			if b.failed > 0 {
				message += fmt.Sprintf(" Unavailable for %d articles.", b.failed)
			}
			s.StatusBar().ShowMessage2(message, 5000)
		}
		b.saved, b.failed = 0, 0
	}
}

func (s *shell) applyOfflineText(id, url string, content reader.Content) bool {
	for i := range s.items {
		a := &s.items[i]
		if a.id == id && a.original == url {
			a.readerHTML, a.readerText = content.HTML, strings.ToLower(content.Text)
			s.index.query = ""
			return true
		}
	}
	return false
}
