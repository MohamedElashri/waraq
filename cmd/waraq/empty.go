package main

import (
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func (s *shell) timelineEmptyPane(unit int) *qt.QWidget {
	s.emptyPane = qt.NewQWidget2()
	box := qt.NewQVBoxLayout(s.emptyPane)
	box.SetContentsMargins(unit, unit, unit, unit)
	box.SetSpacing(unit / 2)
	box.AddStretch()
	s.empty = qt.NewQLabel2()
	s.empty.SetAlignment(qt.AlignCenter)
	s.empty.SetWordWrap(true)
	s.styleEmpty()
	box.AddWidget(s.empty.QWidget)
	s.emptyAction = qt.NewQPushButton2()
	s.emptyAction.OnClicked(func() {
		if s.emptyCommand != nil {
			s.emptyCommand()
		}
	})
	box.AddWidget3(s.emptyAction.QWidget, 0, qt.AlignHCenter)
	box.AddStretch()
	return s.emptyPane
}

func (s *shell) updateTimelineEmpty(scope, query string, unreadOnly bool) {
	message, label := "No articles in this view", ""
	var command func()
	switch {
	case query != "" || s.advanced != (store.SearchFilter{}):
		message, label = "No matching articles", "Clear Search"
		command = func() {
			s.clearQuery()
			s.focusTimeline()
		}
	case scope == "all" && s.session != nil && len(s.session.subs) == 0 && len(s.items) == 0:
		if s.subscribe.DefaultAction().IsEnabled() {
			message, label = "No feeds yet", "Add Feed..."
			command = s.subscribe.DefaultAction().Trigger
		} else {
			message, label = "No feeds cached for this account", "Reconnect"
			command = s.refresh.DefaultAction().Trigger
		}
	case unreadOnly || scope == "unread":
		message, label = "All caught up", "Show All Articles"
		command = func() {
			s.unreadOnly.SetChecked(false)
			s.selectScope("all")
			s.showScope()
		}
	case scope == "continue":
		message = "No articles in progress"
	case scope == "later":
		message = "Nothing saved for later\nChoose Read Later from the Article menu."
	case scope == "starred":
		message = "No starred articles\nPress S on an article to save it here."
	case scope == "today":
		message = "No articles published today"
	case strings.HasPrefix(scope, "folder:"):
		message = "No cached articles in this folder"
	case strings.HasPrefix(scope, "feed:"):
		message = "No cached articles in this feed"
	}
	s.empty.SetText(message)
	s.emptyCommand = command
	s.emptyAction.SetText(label)
	s.emptyAction.SetVisible(command != nil)
}
