package main

import (
	"slices"
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func (s *shell) matchesAdvanced(a *article) bool {
	f := s.advanced
	if f.ReadOnly && !a.read || f.Starred && !a.starred {
		return false
	}
	if f.Days <= 0 {
		return true
	}
	y, m, d := s.day.Date()
	return !a.published.Before(time.Date(y, m, d-f.Days+1, 0, 0, 0, 0, s.day.Location()))
}

func (s *shell) clearQuery() {
	s.advanced = store.SearchFilter{}
	if s.search.Text() == "" {
		s.update(false)
	} else {
		s.search.Clear()
	}
}

func (s *shell) applySearch(v store.SavedSearch) {
	if !slices.ContainsFunc(s.filters, func(f filter) bool { return f.key == v.Scope && !s.smartFeedHidden(f.key) }) {
		s.selectScope(s.filters[s.active].key)
		s.StatusBar().ShowMessage2("This saved search's source is unavailable.", 3500)
		return
	}
	s.advanced = v.Filter
	s.unreadOnly.SetChecked(v.UnreadOnly)
	s.search.BlockSignals(true)
	s.search.SetText(v.Query)
	s.search.BlockSignals(false)
	s.selectScope(v.Scope)
	s.showScope()
}

func (s *shell) removeSearch(i int) {
	s.saved = slices.Delete(s.saved, i, i+1)
	s.refreshTree(s.session.subs)
	s.counts()
}

func (s *shell) advancedSearch() *qt.QDialog {
	d := qt.NewQDialog(s.QWidget)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Advanced Search")
	layout := qt.NewQVBoxLayout(d.QWidget)
	form := qt.NewQFormLayout2()
	form.SetRowWrapPolicy(qt.QFormLayout__WrapLongRows)
	query := qt.NewQLineEdit2()
	query.SetText(s.search.Text())
	form.AddRow3("&Text", query.QWidget)
	scope := qt.NewQComboBox2()
	keys := []string{}
	for i, f := range s.filters {
		if s.smartFeedHidden(f.key) {
			continue
		}
		name := f.node.Text(0)
		if p := f.node.Parent(); p != nil {
			name = p.Text(0) + " / " + name
		}
		scope.AddItem(name)
		keys = append(keys, f.key)
		if i == s.active {
			scope.SetCurrentIndex(len(keys) - 1)
		}
	}
	form.AddRow3("&Source", scope.QWidget)
	state := qt.NewQComboBox2()
	state.AddItems([]string{"Any status", "Unread", "Read"})
	if s.unreadOnly.IsChecked() {
		state.SetCurrentIndex(1)
	} else if s.advanced.ReadOnly {
		state.SetCurrentIndex(2)
	}
	form.AddRow3("Sta&tus", state.QWidget)
	days := []int{0, 1, 7, 30}
	date := qt.NewQComboBox2()
	date.AddItems([]string{"Any time", "Today", "Last 7 days", "Last 30 days"})
	date.SetCurrentIndex(max(0, slices.Index(days, s.advanced.Days)))
	form.AddRow3("&Published", date.QWidget)
	star := qt.NewQCheckBox3("Starred only")
	star.SetChecked(s.advanced.Starred)
	form.AddRow(nil, star.QWidget)
	name := qt.NewQLineEdit2()
	name.SetAccessibleName("Saved search name")
	name.SetPlaceholderText("Optional name for the sidebar")
	name.SetMaxLength(80)
	name.SetEnabled(s.session != nil)
	form.AddRow3("Save &as", name.QWidget)
	layout.AddLayout(form.QLayout)
	warning := qt.NewQLabel2()
	warning.SetWordWrap(true)
	layout.AddWidget(warning.QWidget)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Ok | qt.QDialogButtonBox__Cancel)
	buttons.Button(qt.QDialogButtonBox__Ok).SetText("Search")
	buttons.OnRejected(d.Reject)
	buttons.OnAccepted(func() {
		v := store.SavedSearch{Name: strings.TrimSpace(name.Text()), Query: query.Text(), Scope: keys[scope.CurrentIndex()], UnreadOnly: state.CurrentIndex() == 1, Filter: store.SearchFilter{ReadOnly: state.CurrentIndex() == 2, Days: days[date.CurrentIndex()], Starred: star.IsChecked()}}
		if v.Name != "" && s.session != nil {
			if slices.ContainsFunc(s.saved, func(old store.SavedSearch) bool { return strings.EqualFold(old.Name, v.Name) }) {
				warning.SetText("Choose a different name for this search.")
				name.SetFocus()
				return
			}
			s.saved = append(s.saved, v)
			s.refreshTree(s.session.subs)
			s.counts()
		}
		s.applySearch(v)
		d.Accept()
	})
	layout.AddWidget(buttons.QWidget)
	d.Resize(d.FontMetrics().Height()*24, d.SizeHint().Height())
	d.Open()
	query.SetFocus()
	return d
}
