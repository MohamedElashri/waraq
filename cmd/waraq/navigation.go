package main

import (
	"strings"

	qt "github.com/mappu/miqt/qt6"
)

func (s *shell) navigationCommands(bind func(string, func()) *qt.QAction) *qt.QMenu {
	m := s.menu.AddMenuWithTitle("Navigate")
	add := func(id, label, key string, fn func()) {
		a := bind(key, fn)
		a.SetText(label)
		m.AddAction(a)
		s.addShortcutBinding(id, label, a)
	}
	add("go-to-feed", "Go to Feed or Folder...", "Ctrl+K", func() { s.switchFeed() })
	add("next-unread-feed", "Next Unread Feed", "Ctrl+PgDown", func() { s.stepFeed(1) })
	add("previous-unread-feed", "Previous Unread Feed", "Ctrl+PgUp", func() { s.stepFeed(-1) })
	return m
}

func (s *shell) goToScope(key string) {
	fromUnread := s.filters[s.active].key == "unread"
	s.selectScope(key)
	if fromUnread && s.filters[s.active].isSubscription() {
		s.unreadOnly.SetChecked(true)
	}
	s.showScope()
}

func (s *shell) showScope() {
	s.focusAction.SetChecked(false)
	s.update(false)
	s.filterFeeds()
	s.tree.ScrollToItem(s.filters[s.active].node)
	if s.list.IsVisible() {
		s.list.SetFocus()
	} else {
		s.search.SetFocus()
	}
}

// Walk the sidebar in display order, including collapsed folders. A feed
// without an unread article matching the current search is not a target.
func (s *shell) stepFeed(delta int) {
	query := searchKey(strings.TrimSpace(s.search.Text()))
	results := s.searchRows(query)
	feeds := make(map[string]int)
	for i := range s.items {
		a := &s.items[i]
		// Changing scope will mark the open article read.
		if !a.read && a.id != s.readingID && s.matchesAdvanced(a) && (query == "" || results[i].hit) {
			id := a.feedID
			if id == "" {
				id = a.feed
			}
			key := "feed:" + id
			if _, found := feeds[key]; !found {
				feeds[key] = i
			}
		}
	}
	var keys []string
	start := -1
	for _, f := range s.filters {
		if !strings.HasPrefix(f.key, "folder:") {
			continue
		}
		for j := 0; j < f.node.ChildCount(); j++ {
			idx := f.node.Child(j).Type() - filterType
			if idx == s.active {
				start = len(keys)
			}
			keys = append(keys, s.filters[idx].key)
		}
	}
	if start < 0 && delta < 0 {
		start = len(keys)
	}
	for offset := 1; offset <= len(keys); offset++ {
		i := (start + offset*delta + len(keys)) % len(keys)
		if row, found := feeds[keys[i]]; i != start && found {
			s.goToScope(keys[i])
			if s.previewRow(row) {
				s.update(true)
				s.list.ScrollToItem(s.list.Item(row))
			}
			return
		}
	}
	s.StatusBar().ShowMessage2("No other unread feeds match this search", 2500)
}

func (s *shell) switchFeed() *qt.QDialog {
	d := qt.NewQDialog(s.QWidget)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Go to Feed or Folder")
	layout := qt.NewQVBoxLayout(d.QWidget)
	input := qt.NewQLineEdit2()
	input.SetPlaceholderText("Find a feed or folder")
	input.SetAccessibleName("Find a feed or folder")
	layout.AddWidget(input.QWidget)
	list := qt.NewQListWidget2()
	list.SetAccessibleName("Feeds and folders")
	layout.AddWidget(list.QWidget)
	var keys []string
	for _, f := range s.filters {
		if !strings.HasPrefix(f.key, "feed:") && !strings.HasPrefix(f.key, "folder:") {
			continue
		}
		name := f.node.Text(0)
		if p := f.node.Parent(); p != nil {
			name = p.Text(0) + " / " + name
		}
		item := qt.NewQListWidgetItem7(name, list)
		item.SetIcon(f.node.Icon(0))
		keys = append(keys, f.key)
	}
	empty := qt.NewQLabel3("No matching feeds or folders")
	layout.AddWidget(empty.QWidget)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Open | qt.QDialogButtonBox__Cancel)
	layout.AddWidget(buttons.QWidget)
	open := buttons.Button(qt.QDialogButtonBox__Open)
	open.SetDefault(true)
	filter := func(q string) {
		first := -1
		for i := range keys {
			item := list.Item(i)
			match := strings.Contains(searchKey(item.Text()), searchKey(strings.TrimSpace(q)))
			item.SetHidden(!match)
			if match && first < 0 {
				first = i
			}
		}
		list.SetCurrentRow(first)
		empty.SetVisible(first < 0)
		open.SetEnabled(first >= 0)
	}
	input.OnTextChanged(filter)
	filter("")
	input.OnKeyPressEvent(func(super func(*qt.QKeyEvent), e *qt.QKeyEvent) {
		if e.Key() == int(qt.Key_Down) && list.CurrentRow() >= 0 {
			list.SetFocus()
			return
		}
		super(e)
	})
	accept := func() {
		i := list.CurrentRow()
		if i >= 0 && !list.Item(i).IsHidden() {
			s.goToScope(keys[i])
			d.Accept()
		}
	}
	buttons.OnAccepted(accept)
	buttons.OnRejected(d.Reject)
	list.OnItemActivated(func(*qt.QListWidgetItem) { accept() })
	d.Open()
	input.SetFocus()
	return d
}
