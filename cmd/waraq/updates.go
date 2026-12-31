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
	restart   bool
}

func (s *shell) setupUpdates(open func(*qt.QUrl) bool) {
	u := &s.updates
	u.open = open
	u.check = qt.NewQAction5("Check for Updates...", s.QObject)
	u.check.SetIcon(qt.QIcon_FromTheme("system-software-update"))
	u.check.SetToolTip("Check GitHub for a new Waraq release")
	u.check.OnTriggered(func() { s.checkUpdates(true) })
	s.menu.AddAction(u.check)
	about := qt.NewQAction5("About Waraq", s.QObject)
	about.SetMenuRole(qt.QAction__AboutRole)
	about.SetIcon(s.WindowIcon())
	about.OnTriggered(func() { s.showAbout(open) })
	s.menu.AddAction(about)
}

const checkingUpdates = "Checking for Waraq updates..."

func (s *shell) stopUpdateCheck() {
	u := &s.updates
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
		u.check.SetEnabled(true)
		if s.StatusBar().CurrentMessage() == checkingUpdates {
			s.StatusBar().ClearMessage()
		}
	}
}

func (s *shell) checkUpdates(manual bool) {
	u := &s.updates
	if !u.check.IsEnabled() {
		return
	}
	if u.installed != "" {
		if manual {
			s.promptRestart()
		}
		return
	}
	c := s.session
	if !manual && (version == "dev" || c == nil || c.client == nil ||
		errors.Is(c.failure, freshrss.ErrAuth) || errors.Is(c.syncFailure, freshrss.ErrAuth)) {
		return
	}
	if manual {
		s.StatusBar().ShowMessage(checkingUpdates)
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
				s.updateResult(qt.QMessageBox__Warning, "Could not check GitHub for updates.", "Check your connection and try again later.")
			}
			return
		}
		if r.Version == "" {
			return
		}
		s.showUpdate(r, manual)
	})
}

// A manual check needs a result that stays visible even if the footer
// changes while the reader is syncing.
func (s *shell) updateResult(icon qt.QMessageBox__Icon, title, detail string) {
	s.StatusBar().ShowMessage2(title, 6000)
	box := qt.NewQMessageBox6(icon, "Waraq Update", title, qt.QMessageBox__Close, s.QWidget)
	box.SetAttribute(qt.WA_DeleteOnClose)
	box.SetTextFormat(qt.PlainText)
	box.SetInformativeText(detail)
	box.Open()
}

func (s *shell) promptRestart() {
	u := &s.updates
	s.confirmAction("Waraq Update", "Waraq "+u.installed+" is installed.",
		"Restart now to use the new version, or cancel to keep reading.",
		"Restart", func() { u.restart = s.Close() })
}

func (s *shell) showUpdate(r update.Release, manual bool) {
	u := &s.updates
	if version != "dev" && !r.NewerThan(version) {
		if manual {
			s.updateResult(qt.QMessageBox__Information, "Waraq "+version+" is up to date.", "Automatic checks run daily while connected to FreshRSS.")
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
			s.updateResult(qt.QMessageBox__Warning, "Could not open the release in your browser.", link.ToString())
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
			s.updateResult(qt.QMessageBox__Warning, "Could not install Waraq "+r.Version+".", "Try again or download Waraq from GitHub.")
			return
		}
		u.installed = r.Version
		s.promptRestart()
	})
}
