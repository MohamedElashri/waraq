package main

import (
	"context"
	"maps"
	"slices"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func openLibrary() (*store.DB, store.Library, error) {
	path, err := store.Path()
	if err != nil {
		return nil, store.Library{}, err
	}
	db, err := store.Open(path)
	if err != nil {
		return nil, store.Library{}, err
	}
	lib, err := db.Restore(context.Background())
	return db, lib, err
}

func (s *shell) showLibrary(lib store.Library) {
	v := lib.View
	s.historyLimit = v.History
	s.timeline = v.Timeline
	if s.timeline.Excerpts < 0 || s.timeline.Excerpts > 3 {
		s.timeline.Excerpts = defaultTimeline().Excerpts
	}
	if s.timeline.Density != "Compact" && s.timeline.Density != "Spacious" {
		s.timeline.Density = ""
	}
	s.applyAppearance(v.Appearance)
	if len(v.Geometry) > 0 {
		s.RestoreGeometry(v.Geometry)
	}
	s.restoreWorkspace(v)
	if lib.ID == 0 {
		s.showLogin()
		return
	}
	s.connected(&session{initial: lib})
	if s.requestedSubscription != "" && !s.autoConnect.IsChecked() {
		s.showLogin()
		return
	}
	s.reconnectSaved()
}

func (s *shell) currentView() store.View {
	s.rememberPosition()
	s.savePanes()
	workspace := s.workspace
	workspace.Splitters = maps.Clone(workspace.Splitters)
	workspace.Shortcuts = maps.Clone(workspace.Shortcuts)
	v := store.View{
		Workspace: workspace, History: s.historyLimit, Saved: s.saved, Filter: s.advanced,
		Changes: s.positions, Timeline: s.timeline,
		Geometry: s.SaveGeometry(), Splitter: workspace.Splitters[columns], Appearance: s.appearance,
		Scope: s.filters[s.active].key, Search: s.search.Text(),
		ListScroll: s.list.VerticalScrollBar().Value(), Scroll: s.view.VerticalScrollBar().Value(),
	}
	if s.session != nil {
		v.FullHistoryHead = s.session.fullHead
		v.LastSync = s.session.lastSync
		v.AutoReaderFeeds = s.session.autoReaderFeeds
		v.MutedFeeds = s.session.mutedFeeds
		v.AutoConnect = s.autoConnect.IsChecked()
		v.ManualRead = !s.readOnLeave.IsChecked()
		v.Notify = s.notify.IsChecked()
		v.SyncMinutes, v.NotificationMin = s.syncMinutes, s.notificationMin
		v.UnreadOnly = s.unreadOnly.IsChecked()
		for _, f := range s.filters {
			if f.node.ChildCount() > 0 && !f.node.IsExpanded() {
				v.Collapsed = append(v.Collapsed, f.key)
			}
		}
	}
	if s.current != nil {
		v.Article = s.current.id
		v.ReaderView = s.full.page.on
	}
	return v
}

func (s *shell) saveView(disconnect bool) bool {
	if s.bulk.saving {
		s.StatusBar().ShowMessage2("Saving changes locally. Try again in a moment.", 2500)
		return false
	}
	if s.db == nil {
		return true
	}
	s.closeArticleFind()
	var id int64
	if s.session != nil {
		id = s.session.account
	}
	if err := s.db.SaveView(id, s.currentView(), disconnect); err != nil {
		qt.QMessageBox_Warning(s.QWidget, "Local library", "Could not save the current view. Check storage and try again.")
		return false
	}
	return true
}

func (s *shell) resetLibrary(subs []freshrss.Subscription, items []article, v store.View) {
	s.stopSearch()
	s.index = searchIndex{}
	s.bulk.selected = nil
	s.bulk.initial = nil
	s.saved, s.advanced = v.Saved, v.Filter
	s.positions = v.Changes
	s.closeArticleFind()
	s.unreadOnly.SetChecked(v.UnreadOnly)
	s.full.page.reset(nil)
	s.resetImages()
	s.current = nil
	s.readingID = ""
	s.view.Clear()
	// A new account can have the same number of rows and even the same
	// article IDs. Never reuse labels or tooltips from the previous library.
	s.list.BlockSignals(true)
	s.list.Clear()
	s.list.BlockSignals(false)
	s.items = items
	s.populateTree(subs)

	s.selectScope(v.Scope)
	for _, f := range s.filters {
		if f.node.ChildCount() > 0 && slices.Contains(v.Collapsed, f.key) {
			f.node.SetExpanded(false)
		}
	}
	s.search.BlockSignals(true)
	s.search.SetText(v.Search)
	s.search.BlockSignals(false)
	// Restore the open article even if it was marked read in Unread
	// or unstarred in Starred. A preview never marks an article read.
	filter := s.filters[s.active]
	for i := range s.items {
		if s.items[i].id != v.Article {
			continue
		}
		if filter.match(&s.items[i]) || filter.key == "unread" || filter.key == "starred" {
			s.current = &s.items[i]
			s.full.page.reset(s.current)
			s.full.page.on = v.ReaderView && s.current.readerHTML != ""
			s.render()
		}
		break
	}
	s.load(items)
	switch {
	case s.list.IsVisible():
		s.list.SetFocus()
	case s.current != nil:
		s.view.SetFocus()
	case v.Search != "":
		s.search.SetFocus()
		s.search.SetCursorPosition(cursorLength(v.Search))
	}
	s.list.DoItemsLayout()
	s.list.VerticalScrollBar().SetValue(v.ListScroll)
	if s.current != nil && s.current.id == v.Article {
		// Version 4 saved only the active article's absolute offset.
		if s.position().Max > 0 {
			s.restorePosition()
		} else if v.ReaderView == s.full.page.on {
			s.view.VerticalScrollBar().SetValue(v.Scroll)
		}
	}
}

func (s *shell) selectScope(key string) {
	for i, f := range s.filters {
		if f.key == key && !s.smartFeedHidden(key) {
			s.tree.BlockSignals(true)
			if folder := f.node.Parent(); folder != nil {
				folder.SetExpanded(true)
			}
			s.tree.SetCurrentItem(f.node)
			s.tree.BlockSignals(false)
			s.active = i
			break
		}
	}
}
