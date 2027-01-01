package main

import (
	"time"

	qt "github.com/mappu/miqt/qt6"
)

// Keep routine counts in Account. The footer is reserved for work in
// progress, recoverable problems, pending writes and recent explicit edits.
func (s *shell) setStatus(text string, attention bool) {
	s.accountSummary.SetText(text)
	s.status.SetText(text)
	s.updateConnectionDetails()
	s.fitStatus()
	s.attention = attention
	s.updateFooter()
}

func (s *shell) updateConnectionDetails() {
	details := s.status.Text()
	if s.session != nil {
		details += "\n" + s.lastSuccessfulSync()
	}
	s.syncButton.DefaultAction().SetToolTip("Sync FreshRSS (F5)\n" + details)
	s.syncButton.SetAccessibleDescription(details)
	s.refresh.SetAccessibleDescription(details)
	if s.tools.offline != nil {
		indicator := s.tools.bar.WidgetForAction(s.tools.offline)
		indicator.SetToolTip(details)
		indicator.SetAccessibleDescription(details)
	}
}

func (s *shell) lastSuccessfulSync() string {
	if c := s.session; c != nil && c.lastSync > 0 {
		return "Last successful sync " + time.Unix(c.lastSync, 0).Local().Format("2 Jan 2006 at 15:04")
	}
	return "No successful sync recorded"
}

func (s *shell) cachedReading() string {
	if len(s.items) == 0 {
		return "No articles cached yet."
	}
	return "Cached articles are available."
}

// QStatusBar needs an explicit height for a wrapped label beside Undo.
func (s *shell) fitStatus() {
	label := s.status
	width := label.Width()
	if !label.IsVisible() {
		// Before the first show the label still has Qt's placeholder width.
		width = s.Width()
	}
	label.SetFixedHeight(max(2*label.FontMetrics().Height(), label.HeightForWidth(width)))
}

func (s *shell) updateFooter() {
	bar := s.StatusBar()
	// Qt can show normal widgets over a message when the bar starts hidden.
	message := bar.CurrentMessage() != ""
	s.status.SetVisible(!message)
	bar.SetVisible(s.attention || !s.bulk.undo.IsHidden() || message)
}

func (s *shell) accountMenu() {
	account := s.menu.AddMenuWithTitle("Account")
	s.accountSummary = qt.NewQAction5(s.status.Text(), account.QObject)
	s.accountSummary.SetEnabled(false)
	account.AddAction(s.accountSummary)
	lastSync := qt.NewQAction5("", account.QObject)
	lastSync.SetEnabled(false)
	account.AddAction(lastSync)
	account.OnAboutToShow(func() {
		lastSync.SetVisible(s.session != nil)
		lastSync.SetText(s.lastSuccessfulSync())
	})
	account.AddSeparator()
	s.subscriptionCommands(account)
	account.AddAction(s.pendingButton.DefaultAction())
	s.autoConnect = qt.NewQAction5("Reconnect Automatically", account.QObject)
	s.autoConnect.SetCheckable(true)
	s.autoConnect.SetEnabled(false)
	s.autoConnect.SetToolTip("Use the saved desktop keyring sign-in at startup or when FreshRSS rejects the session")
	s.retryConnect = qt.NewQTimer2(s.QObject)
	s.retryConnect.SetSingleShot(true)
	s.retryConnect.OnTimeout(s.reconnectSaved)
	s.autoConnect.OnTriggered(func() {
		if s.autoConnect.IsChecked() {
			s.reconnectSaved()
		} else {
			s.stopReconnect()
			if s.session != nil && s.session.client == nil {
				s.offlineStatus(len(s.items))
			} else if s.session != nil && !s.session.canLoadRemote() {
				s.runNext()
			}
		}
	})
	s.readOnLeave = qt.NewQAction5("Mark Read When Leaving an Article", account.QObject)
	s.readOnLeave.SetCheckable(true)
	s.readOnLeave.SetChecked(true)
	s.readOnLeave.SetEnabled(false)
	s.readOnLeave.OnToggled(func(enabled bool) {
		if !enabled {
			s.readingID = ""
		}
	})
	s.notify = qt.NewQAction5("Notify About New Articles", account.QObject)
	s.notify.SetCheckable(true)
	s.notify.SetEnabled(false)
	s.notify.SetToolTip("Show a desktop notification with the unread arrival count")
	for _, b := range []*qt.QToolButton{s.syncButton, s.refresh, s.account} {
		a := b.DefaultAction()
		s.AddAction(a)
		account.AddAction(a)
	}
}
