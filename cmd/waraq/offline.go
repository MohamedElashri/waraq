package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/publicweb"
	"waraq/internal/reader"
)

type offlineTarget struct{ id, url string }
type offlineBatch struct {
	progress    *qt.QProgressDialog
	cancel      context.CancelFunc
	targets     []offlineTarget
	done, saved int
}

func (s *shell) offlineTargets() []offlineTarget {
	var targets []offlineTarget
	for i := range s.items {
		a := &s.items[i]
		if len(s.bulk.selected) > 1 && !s.bulk.selected[a.id] || len(s.bulk.selected) < 2 && s.current != a {
			continue
		}
		if a.readerHTML == "" && publicweb.AllowedURL(a.original) {
			targets = append(targets, offlineTarget{a.id, a.original})
		}
	}
	return targets
}

func (s *shell) prepareOffline() {
	c := s.session
	if c == nil || !c.canLoadRemote() || s.full.batch != nil {
		return
	}
	targets := s.offlineTargets()
	if len(targets) == 0 {
		s.StatusBar().ShowMessage2("No uncached public HTTPS articles selected.", 3500)
		return
	}
	title := fmt.Sprintf("Download Reader View text for %d selected articles?", len(targets))
	if len(targets) == 1 {
		title = "Download Reader View text for one article?"
	}
	s.confirmAction("Offline Reading", title, "Publishers can see your IP address. Waraq will skip images and save extracted articles unencrypted on this device.", "Download Text", func() {
		if c == s.session && c.canLoadRemote() && s.full.batch == nil {
			s.startPreparation(targets)
		}
	})
}

func (s *shell) stopPreparation() {
	if batch := s.full.batch; batch != nil {
		s.full.batch = nil
		batch.cancel()
		batch.progress.Hide()
		batch.progress.DeleteLater()
	}
}

func (s *shell) startPreparation(targets []offlineTarget) {
	c := s.session
	ctx, cancel := context.WithCancel(c.ctx)
	progress := qt.NewQProgressDialog5("Downloading article text...", "Stop", 0, len(targets), s.QWidget)
	progress.SetWindowTitle("Offline Reading")
	progress.SetMinimumDuration(0)
	b := &offlineBatch{progress: progress, cancel: cancel, targets: targets}
	s.full.batch = b
	s.readerActions()
	progress.OnCanceled(func() {
		if s.full.batch == b {
			s.stopPreparation()
			s.update(true)
			s.StatusBar().ShowMessage2(fmt.Sprintf("Stopped. Articles saved: %d.", b.saved), 4000)
		}
	})
	s.prepareNext(ctx, b)
}

// Fetch sequentially and recheck the selected ID and URL before each request.
// Never navigate the reader or reuse a publisher change as permission.
func (s *shell) prepareNext(ctx context.Context, b *offlineBatch) {
	for b.done < len(b.targets) {
		target := b.targets[b.done]
		if slices.ContainsFunc(s.items, func(a article) bool { return a.id == target.id && a.original == target.url && a.readerHTML == "" }) {
			break
		}
		b.done++
	}
	if b.done == len(b.targets) {
		s.stopPreparation()
		s.update(true)
		s.StatusBar().ShowMessage2(fmt.Sprintf("Offline articles saved: %d of %d.", b.saved, b.done), 5000)
		return
	}
	b.progress.SetValue(b.done)
	target := b.targets[b.done]
	db, account, fetch := s.db, s.session.account, s.full.fetch
	background(ctx, func(ctx context.Context) (reader.Content, error) {
		return extractPage(ctx, db, account, target.id, target.url, fetch)
	}, func(content reader.Content, err error) {
		b.done++
		if err == nil {
			for i := range s.items {
				a := &s.items[i]
				if a.id == target.id && a.original == target.url {
					a.readerHTML, a.readerText = content.HTML, strings.ToLower(content.Text)
					s.index.query = ""
					b.saved++
					break
				}
			}
		}
		s.prepareNext(ctx, b)
	})
}
