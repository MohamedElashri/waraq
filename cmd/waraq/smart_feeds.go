package main

import (
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"
)

func (s *shell) smartFeedHidden(key string) bool {
	return key != "all" && !strings.Contains(key, ":") && slices.Contains(s.workspace.HiddenSmartFeeds, key)
}

// Keep filter IDs stable. Only change the display order of the smart feeds
// preceding the folder: and feed: scopes. Ignore unknown and duplicate IDs.
func (s *shell) smartFeeds(order []string) []filter {
	var feeds []filter
	for _, f := range s.filters {
		if strings.Contains(f.key, ":") {
			break
		}
		feeds = append(feeds, f)
	}
	rank := func(key string) int {
		if i := slices.Index(order, key); i >= 0 {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(feeds, func(a, b filter) int { return rank(a.key) - rank(b.key) })
	return feeds
}

func (s *shell) arrangeSmartFeeds() {
	for i, f := range s.smartFeeds(s.workspace.SmartFeedOrder) {
		// The first row is the non-selectable Smart Feeds heading.
		if old := s.tree.IndexOfTopLevelItem(f.node); old != i+1 {
			s.tree.InsertTopLevelItem(i+1, s.tree.TakeTopLevelItem(old))
		}
		f.node.SetHidden(s.smartFeedHidden(f.key))
	}
}

func (s *shell) configureSmartFeeds() *qt.QDialog {
	d, layout, list := orderedListDialog(s.settingsParent(), "Configure Smart Feeds",
		"Choose which smart feeds to show. The All articles feed is always visible.", "Smart feeds")
	fill := func(reset bool) {
		list.Clear()
		order := s.workspace.SmartFeedOrder
		if reset {
			order = nil
		}
		for _, f := range s.smartFeeds(order) {
			item := qt.NewQListWidgetItem10(f.node.Icon(0), f.node.Text(0), list, f.node.Type())
			item.SetCheckState(qt.Checked)
			if f.key == "all" {
				item.SetFlags(item.Flags() &^ qt.ItemIsUserCheckable)
			} else if !reset && s.smartFeedHidden(f.key) {
				item.SetCheckState(qt.Unchecked)
			}
		}
		list.SetCurrentRow(0)
		list.SetFocus()
	}
	orderButtons(d, layout, func() { fill(true) })
	d.OnAccepted(func() {
		w := &s.workspace
		w.SmartFeedOrder, w.HiddenSmartFeeds = nil, nil
		for i := range list.Count() {
			item := list.Item(i)
			key := s.filters[item.Type()-filterType].key
			w.SmartFeedOrder = append(w.SmartFeedOrder, key)
			if item.CheckState() == qt.Unchecked && key != "all" {
				w.HiddenSmartFeeds = append(w.HiddenSmartFeeds, key)
			}
		}
		s.tree.BlockSignals(true)
		s.arrangeSmartFeeds()
		fallback := s.smartFeedHidden(s.filters[s.active].key)
		if fallback {
			s.active = 0
		}
		s.tree.SetCurrentItem(s.filters[s.active].node)
		s.tree.BlockSignals(false)
		if fallback {
			s.unreadOnly.SetChecked(false)
			s.update(true)
		}
	})
	unit := d.FontMetrics().LineSpacing()
	d.Resize(min(s.Width(), 28*unit), min(s.Height(), 16*unit))
	fill(false)
	d.Open()
	return d
}
