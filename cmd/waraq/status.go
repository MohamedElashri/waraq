package main

import qt "github.com/mappu/miqt/qt6"

// Keep routine counts in Account. The footer is reserved for work in
// progress, recoverable problems, pending writes and recent explicit edits.
func (s *shell) setStatus(text string, attention bool) {
	s.accountSummary.SetText(text)
	s.status.SetText(text)
	s.fitStatus()
	s.attention = attention
	s.updateFooter()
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
	account.AddSeparator()
	history := qt.NewQAction5("Article History...", account.QObject)
	history.OnTriggered(s.showHistorySettings)
	account.AddAction(history)
	s.subscriptionCommands(account)
	account.AddAction(s.pendingButton.DefaultAction())
	s.autoConnect = qt.NewQAction5("Reconnect on Startup", account.QObject)
	s.autoConnect.SetCheckable(true)
	s.autoConnect.SetEnabled(false)
	s.autoConnect.SetToolTip("Use the saved desktop keyring sign-in for this account")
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
			}
		}
	})
	account.AddAction(s.autoConnect)
	s.readOnLeave = qt.NewQAction5("Mark Read When Leaving an Article", account.QObject)
	s.readOnLeave.SetCheckable(true)
	s.readOnLeave.SetChecked(true)
	s.readOnLeave.SetEnabled(false)
	s.readOnLeave.OnToggled(func(enabled bool) {
		if !enabled {
			s.readingID = ""
		}
	})
	account.AddAction(s.readOnLeave)
	s.notify = qt.NewQAction5("Notify About New Articles", account.QObject)
	s.notify.SetCheckable(true)
	s.notify.SetEnabled(false)
	s.notify.SetToolTip("Show a desktop notification with the unread arrival count")
	account.AddAction(s.notify)
	for _, b := range []*qt.QToolButton{s.syncButton, s.refresh, s.account} {
		a := b.DefaultAction()
		s.AddAction(a)
		account.AddAction(a)
	}
}
