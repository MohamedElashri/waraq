package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/update"
)

type updateControls struct {
	check     *qt.QAction
	open      func(*qt.QUrl) bool
	transport http.RoundTripper
	cancel    context.CancelFunc
	installed string
}

func (s *shell) setupUpdates(open func(*qt.QUrl) bool) {
	u := &s.updates
	u.open = open
	u.check = qt.NewQAction5("Check for Updates...", s.QObject)
	u.check.SetIcon(qt.QIcon_FromTheme("system-software-update"))
	u.check.SetToolTip("Check GitHub for a new Waraq release")
	u.check.OnTriggered(func() { s.checkUpdates(true) })
	s.menu.AddAction(u.check)
}

func (s *shell) stopUpdateCheck() {
	u := &s.updates
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
		u.check.SetEnabled(true)
	}
}

func (s *shell) checkUpdates(manual bool) {
	u := &s.updates
	if !u.check.IsEnabled() {
		return
	}
	c := s.session
	if !manual && (version == "dev" || c == nil || c.client == nil ||
		errors.Is(c.failure, freshrss.ErrAuth) || errors.Is(c.syncFailure, freshrss.ErrAuth)) {
		return
	}
	if manual {
		s.StatusBar().ShowMessage2("Checking for Waraq updates...", 5000)
	}
	u.check.SetEnabled(false)
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	transport := u.transport
	background(ctx, func(ctx context.Context) (update.Release, error) {
		if !update.ShouldCheck(manual, time.Now()) {
			return update.Release{}, nil
		}
		return update.Latest(ctx, transport)
	}, func(r update.Release, err error) {
		s.stopUpdateCheck()
		if err != nil {
			if manual {
				s.StatusBar().ShowMessage2("Could not check GitHub for updates. Try again later.", 7000)
			}
			return
		}
		if r.Version == "" {
			return
		}
		if manual {
			s.StatusBar().ClearMessage()
		}
		s.showUpdate(r, manual)
	})
}

func (s *shell) showUpdate(r update.Release, manual bool) {
	u := &s.updates
	if r.Version == u.installed {
		if manual {
			s.StatusBar().ShowMessage2("Restart Waraq to use version "+r.Version+".", 6000)
		}
		return
	}
	if version != "dev" && !r.NewerThan(version) {
		if manual {
			s.StatusBar().ShowMessage2("Waraq "+version+" is up to date.", 6000)
		}
		return
	}
	title := "Waraq " + r.Version + " is available."
	if r.Digest != "" && update.Managed(version) {
		s.confirmAction("Waraq Update", title, "Download and verify the update from GitHub? The new version will take effect the next time you start Waraq.", "Install Update", func() {
			s.installUpdate(r)
		})
		return
	}
	s.confirmAction("Waraq Update", title, "Open the release on GitHub to download it. This installation will stay unchanged.", "View Release", func() {
		link := qt.NewQUrl3(update.Releases + "/tag/v" + r.Version)
		defer link.Delete()
		if !u.open(link) {
			s.StatusBar().ShowMessage2("Could not open the release in your browser.", 6000)
		}
	})
}

func (s *shell) installUpdate(r update.Release) {
	u := &s.updates
	u.check.SetEnabled(false)
	u.check.SetText("Installing Update...")
	s.StatusBar().ShowMessage("Downloading and verifying Waraq " + r.Version + "...")
	// The installer bounds its download and must finish its swap even on exit.
	ctx, cancel := context.WithCancel(context.Background())
	s.OnDestroyed(cancel)
	background(ctx, func(context.Context) (struct{}, error) {
		return struct{}{}, r.Install(version)
	}, func(_ struct{}, err error) {
		cancel()
		u.check.SetEnabled(true)
		u.check.SetText("Check for Updates...")
		if err != nil {
			s.StatusBar().ShowMessage2("Update failed. Try again or download Waraq from GitHub.", 10000)
			return
		}
		u.installed = r.Version
		s.StatusBar().ShowMessage2("Waraq "+r.Version+" installed. Restart Waraq to use it.", 15000)
	})
}
