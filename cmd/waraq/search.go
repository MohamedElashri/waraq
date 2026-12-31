package main

import (
	"html"
	"runtime"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func (s *shell) setupSearch() {
	field := qt.NewQLineEdit2()
	s.search = field
	field.SetAccessibleName("Search articles")
	field.SetClearButtonEnabled(true)
	s.searchIcon = field.AddAction2(s.symbol("edit-find"), qt.QLineEdit__LeadingPosition)
	s.searchIcon.SetToolTip("Search options and recent searches (Alt+Down)")
	menu := qt.NewQMenu4("Search Options", s.QWidget)
	allowModifiedEscape(menu, qt.AltModifier)
	s.searchOptions = menu
	refresh := s.setupSearchOptions()
	popup := func() {
		// Recent queries can make the menu wider than the field.
		refresh()
		offset := field.Width() - menu.SizeHint().Width()
		x := min(0, offset)
		if field.IsRightToLeft() {
			x = max(0, offset)
		}
		point := qt.NewQPoint2(x, field.Height())
		defer point.Delete()
		menu.Popup(field.MapToGlobalWithQPoint(point))
	}
	s.searchIcon.OnTriggered(popup)
	options := qt.NewQAction4(field.QObject)
	shortcut(options, "Alt+Down")
	options.SetShortcutContext(qt.WidgetShortcut)
	options.OnTriggered(popup)
	field.QWidget.AddAction(options)
	field.OnFocusInEvent(func(super func(*qt.QFocusEvent), e *qt.QFocusEvent) {
		super(e)
		s.sizeSearch(true)
	})
	field.OnFocusOutEvent(func(super func(*qt.QFocusEvent), e *qt.QFocusEvent) {
		super(e)
		if e.Reason() != qt.PopupFocusReason {
			s.sizeSearch(false)
		}
	})
	field.OnEditingFinished(s.rememberSearch)
}

func (s *shell) sizeSearch(focus bool) {
	unit := s.FontMetrics().Height()
	width := 12
	if focus {
		width = 20
	}
	s.search.SetMaximumWidth(width * unit)
	s.search.SetFrame(focus)
	p := qt.NewQPalette()
	defer p.Delete()
	if !focus {
		base := s.Palette()
		defer runtime.KeepAlive(base)
		p.SetBrush(qt.QPalette__Base, base.AlternateBase())
	}
	s.search.SetPalette(p)
}

func (s *shell) searchScope() {
	name := s.filters[s.active].node.Text(0)
	s.search.SetPlaceholderText("Search " + name)
	s.search.SetAccessibleDescription("Search in " + name + ". Alt+Down for options.")
	s.search.SetToolTip("Search in " + html.EscapeString(name) + shortcutHint(s.shortcutAction("find-articles")) + ". Alt+Down for options.")
}

// Only completed queries enter the session list. The active query is
// separately part of the existing saved view.
func (s *shell) rememberSearch() {
	q := strings.TrimSpace(s.search.Text())
	if q == "" {
		return
	}
	recent := slices.DeleteFunc(s.recentSearches, func(previous string) bool { return strings.EqualFold(previous, q) })
	s.recentSearches = append([]string{q}, recent[:min(len(s.recentActions)-1, len(recent))]...)
}

func (s *shell) clearSearches() {
	s.recentSearches = nil
	for _, action := range s.recentActions {
		action.SetText("")
		action.SetVisible(false)
	}
}

func (s *shell) setupSearchOptions() func() {
	menu := s.searchOptions
	add := func(label string, fn func()) *qt.QAction {
		a := qt.NewQAction5(label, menu.QObject)
		a.OnTriggered(func() {
			s.focusAction.SetChecked(false)
			fn()
			s.search.SetFocus()
		})
		menu.AddAction(a)
		return a
	}
	all := add("Search All Articles", func() {
		s.advanced = store.SearchFilter{}
		s.unreadOnly.SetChecked(false)
		if s.active == 0 {
			s.update(false)
		} else {
			s.tree.SetCurrentItem(s.filters[0].node)
		}
	})
	only := add("Unread Only", s.unreadOnly.Click)
	only.SetCheckable(true)
	clearQuery := add("Clear Search", s.clearQuery)
	advanced := qt.NewQAction5("Advanced Search...", menu.QObject)
	advanced.OnTriggered(func() { s.advancedSearch() })
	menu.AddAction(advanced)
	remove := menu.AddMenuWithTitle("Remove Saved Search")
	remove.OnAboutToShow(func() {
		remove.Clear()
		for i, v := range s.saved {
			a := qt.NewQAction5(strings.ReplaceAll(v.Name, "&", "&&"), remove.QObject)
			a.OnTriggered(func() { s.removeSearch(i) })
			remove.AddAction(a)
		}
	})
	heading := menu.AddSection("Recent Searches")
	recent := &s.recentActions
	for i := range recent {
		recent[i] = add("", func() {
			if i < len(s.recentSearches) {
				s.search.SetText(s.recentSearches[i])
				s.rememberSearch()
			}
		})
	}
	menu.AddSeparator()
	forget := add("Clear Recent Searches", s.clearSearches)
	refresh := func() {
		all.SetEnabled(s.active != 0 || s.unreadOnly.IsChecked() || s.advanced != (store.SearchFilter{}))
		remove.MenuAction().SetEnabled(len(s.saved) > 0)
		unread := s.filters[s.active].key == "unread"
		only.SetChecked(s.unreadOnly.IsChecked() || unread)
		only.SetEnabled(!unread)
		clearQuery.SetEnabled(s.search.Text() != "" || s.advanced != (store.SearchFilter{}))
		heading.SetVisible(len(s.recentSearches) > 0)
		forget.SetVisible(len(s.recentSearches) > 0)
		for i, action := range recent {
			action.SetVisible(i < len(s.recentSearches))
			if i < len(s.recentSearches) {
				label := menu.FontMetrics().ElidedText(s.recentSearches[i], qt.ElideRight, menu.FontMetrics().Height()*22)
				action.SetText(strings.ReplaceAll(label, "&", "&&"))
			}
		}
	}
	menu.OnAboutToShow(refresh)
	return refresh
}
