package main

import (
	"context"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/publicweb"
	"waraq/internal/reader"
	"waraq/internal/store"
)

const readerLoading = "Loading Reader View..."
const readerTip = "Reader View (Ctrl+Shift+R). Loading the page shares your IP address with the website."
const savedReaderView = "saved"
const copyReaderLink = "copy"

type readerControls struct {
	toggle, prefer *qt.QAction
	prepare        *qt.QAction
	batch          *offlineBatch
	fetch          func(context.Context, string) ([]byte, error)
	page           readerPage
}

type readerPage struct {
	id, original, feed string
	on, failed         bool
	cancel             context.CancelFunc
}

func (p *readerPage) stop() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func (p *readerPage) reset(a *article) {
	p.stop()
	*p = readerPage{}
	if a != nil {
		p.id, p.original, p.feed = a.id, a.original, a.feedID
	}
}

func (s *shell) setupReader(action *qt.QAction) {
	action.SetCheckable(true)
	action.SetAutoRepeat(false)
	shortcut(action, "Ctrl+Shift+R")
	s.AddAction(action)
	prefer := qt.NewQAction5("Prefer Reader View for This Feed", s.QObject)
	prefer.SetCheckable(true)
	prefer.OnTriggered(s.toggleReaderFeed)
	prepare := qt.NewQAction5("Prepare for Offline Reading...", s.QObject)
	prepare.OnTriggered(s.prepareOffline)
	s.full = readerControls{toggle: action, prefer: prefer, fetch: publicweb.FetchHTML, prepare: prepare}
}

func (s *shell) readerActions() {
	u, a, c := &s.full, s.current, s.session
	p := &u.page
	hasFeed := c != nil && a != nil && a.feedID != ""
	u.prefer.SetEnabled(hasFeed)
	u.prefer.SetChecked(hasFeed && c.readerFeeds[a.feedID])
	cached := a != nil && a.readerHTML != ""
	eligible := a != nil && publicweb.AllowedURL(a.original)
	online := c != nil && c.canLoadRemote()
	u.prepare.SetEnabled(online && u.batch == nil && (len(s.bulk.selected) > 1 || eligible && !cached))
	u.toggle.SetEnabled(cached || eligible && online)
	u.toggle.SetChecked(p.on || p.cancel != nil)
	label, tip := "Reader View", readerTip
	switch {
	case p.cancel != nil:
		label, tip = "Stop Loading Reader View", "Stop loading Reader View (Ctrl+Shift+R)"
	case p.on:
		tip = "Saved for offline reading. Show feed article (Ctrl+Shift+R)"
	case cached:
		tip = "Show saved Reader View (Ctrl+Shift+R)"
	case !eligible:
		tip = "Reader View needs a public HTTPS article link."
	case !online:
		tip = "Sign in to load Reader View for this article."
	case p.failed:
		label = "Retry Reader View"
	}
	if u.toggle.Text() != label {
		icon, short := s.symbol("view-readermode"), "Reader View"
		if p.cancel != nil {
			icon, short = s.icon("process-stop", qt.QStyle__SP_BrowserStop), "Stop"
		} else if p.failed {
			icon, short = s.icon("view-refresh", qt.QStyle__SP_BrowserReload), "Retry"
		}
		u.toggle.SetIcon(icon)
		u.toggle.SetText(label)
		u.toggle.SetIconText(short)
	}
	if p.cancel == nil && s.StatusBar().CurrentMessage() == readerLoading {
		s.StatusBar().ClearMessage()
	}
	u.toggle.SetToolTip(tip)
}

// Preview and reflow use cached text and never start a page request.
func (s *shell) prepareReader() {
	p, a := &s.full.page, s.current
	if a == nil || p.id != a.id || p.original != a.original || p.feed != a.feedID {
		p.reset(a)
		if a != nil && a.readerHTML != "" {
			p.on = s.appearance.DefaultReaderView == savedReaderView || s.readerMatch(searchKey(strings.TrimSpace(s.search.Text()))) ||
				(s.session != nil && s.session.readerFeeds[a.feedID])
			if s.filters[s.active].key == "continue" {
				_, p.on = s.progress(a)
			}
		}
	}
	s.readerActions()
}

func (s *shell) readerMatch(query string) bool {
	a := s.current
	return a != nil && query != "" && strings.Contains(searchKey(a.readerText), query) && !strings.Contains(searchKey(a.name+" "+a.text), query)
}

func (s *shell) switchReader() {
	p := &s.full.page
	s.rememberPosition()
	p.on = !p.on
	s.render()
	if visit := s.currentVisit(); visit != nil {
		visit.reader = p.on
	}
}

func (s *shell) toggleReader() {
	p, c, a := &s.full.page, s.session, s.current
	if p.cancel != nil {
		p.stop()
		s.readerActions()
		s.StatusBar().ShowMessage2("Reader View stopped", 2000)
		return
	}
	if a.readerHTML != "" {
		s.switchReader()
		return
	}
	if c == nil || !c.canLoadRemote() || !publicweb.AllowedURL(a.original) {
		s.readerActions()
		return
	}
	ctx, cancel := context.WithCancel(c.ctx)
	p.cancel, p.failed = cancel, false
	s.readerActions()
	s.StatusBar().ShowMessage(readerLoading)
	db, account, id, original, fetch := s.db, c.account, a.id, a.original, s.full.fetch
	background(ctx, func(ctx context.Context) (reader.Content, error) {
		return extractPage(ctx, db, account, id, original, fetch)
	}, func(content reader.Content, err error) {
		p.stop()
		if err != nil {
			p.failed = true
			s.readerActions()
			message := "Reader View unavailable. Try again or open the original."
			if content.HTML != "" {
				message = "Could not save Reader View. Check local storage."
			}
			s.StatusBar().ShowMessage2(message, 5000)
			return
		}
		s.current.readerHTML, s.current.readerText = content.HTML, strings.ToLower(content.Text)
		s.index.query = ""
		s.switchReader()
		s.update(true)
	})
}

func (s *shell) toggleReaderFeed() {
	c, feed := s.session, s.current.feedID
	allow := !c.readerFeeds[feed]
	s.readerActions()
	apply := func() {
		if c != s.session || s.current == nil || s.current.feedID != feed {
			return
		}
		if err := s.db.SetReaderFeed(c.account, feed, allow); err != nil {
			s.StatusBar().ShowMessage2("Could not save Reader View preference. Check local storage.", 4000)
			return
		}
		if c.readerFeeds == nil {
			c.readerFeeds = make(map[string]bool)
		}
		c.readerFeeds[feed] = allow
		if !allow {
			s.full.page.stop()
		}
		s.readerActions()
	}
	if allow {
		s.confirmAction("Reader View", "Prefer Reader View for "+s.current.feed+"?",
			"While signed in, opening an article will request its page unless already saved. The website can see your IP address and track visits. Previews never request pages. Image settings stay separate.",
			"Prefer Reader View", apply)
	} else {
		apply()
	}
}

func extractPage(ctx context.Context, db *store.DB, account int64, id, original string, fetch func(context.Context, string) ([]byte, error)) (reader.Content, error) {
	data, err := fetch(ctx, original)
	if err != nil {
		return reader.Content{}, err
	}
	if err = ctx.Err(); err != nil {
		return reader.Content{}, err
	}
	content, err := reader.Extract(data, original)
	if err != nil {
		return reader.Content{}, err
	}
	return content, db.SaveReader(ctx, account, id, original, content.HTML, content.Text)
}
