package main

import (
	"strings"

	qt "github.com/mappu/miqt/qt6"
)

func (s *shell) libraryKey(item *qt.QTreeWidgetItem) string {
	if item == nil {
		return ""
	}
	row := item.Type() - filterType
	if row < 0 || row >= len(s.filters) {
		return ""
	}
	return s.filters[row].key
}

func (s *shell) moveFeed(c *session, key, folder string) {
	sub, found := s.subscriptionForKey(key)
	if !found || sub.Folder == folder {
		return
	}
	if problem := s.subscriptionProblem(c, "edit", sub); problem != "" {
		s.StatusBar().ShowMessage2(problem, 5000)
		return
	}
	sub.Folder = folder
	s.changeSubscription("edit", sub)
}

func (s *shell) feedMoveMenu(parent *qt.QMenu, key string) *qt.QMenu {
	sub, found := s.subscriptionForKey(key)
	if !found {
		return nil
	}
	c := s.session
	menu := parent.AddMenuWithTitle("Move to Folder")
	menu.MenuAction().SetEnabled(c.canLoadRemote())
	add := func(folder, name string) {
		a := menu.AddActionWithText(strings.ReplaceAll(name, "&", "&&"))
		a.SetEnabled(folder != sub.Folder)
		a.OnTriggered(func() { s.moveFeed(c, key, folder) })
	}
	add("", "Uncategorized")
	for _, entry := range s.filters {
		if folder, ok := strings.CutPrefix(entry.key, "folder:"); ok && folder != "" {
			add(folder, entry.node.Text(0))
		}
	}
	return menu
}

func (s *shell) setupFeedDragging() {
	const format = "application/x-waraq-feed"
	tree := s.tree
	tree.SetDragDropMode(qt.QAbstractItemView__DragDrop)
	tree.SetDropIndicatorShown(false)
	var account *session
	var dragged string
	mark := func(folder string) {
		if s.feedDropTarget != folder {
			s.feedDropTarget = folder
			tree.Viewport().Update()
		}
	}
	belongs := func(e *qt.QDropEvent) bool {
		source := e.Source()
		return account != nil && account == s.session && source != nil && source.UnsafePointer() == tree.QObject.UnsafePointer() && e.MimeData().HasFormat(format)
	}
	target := func(e *qt.QDropEvent) (string, bool) {
		point := e.Position().ToPoint()
		folder, ok := strings.CutPrefix(s.libraryKey(tree.ItemAt(point)), "folder:")
		sub, subscribed := s.subscriptionForKey(dragged)
		return folder, ok && subscribed && folder != sub.Folder && s.subscriptionReadiness(account) == ""
	}
	tree.OnStartDrag(func(_ func(qt.DropAction), _ qt.DropAction) {
		key := s.libraryKey(tree.CurrentItem())
		sub, valid := s.subscriptionForKey(key)
		if !valid {
			return
		}
		if problem := s.subscriptionProblem(s.session, "edit", sub); problem != "" {
			s.StatusBar().ShowMessage2(problem, 5000)
			return
		}
		account, dragged = s.session, key
		drag := qt.NewQDrag(tree.QObject)
		data := qt.NewQMimeData()
		data.SetData(format, nil)
		drag.SetMimeData(data)
		drag.Exec2(qt.MoveAction, qt.MoveAction)
		account, dragged = nil, ""
		mark("")
	})
	tree.OnDragEnterEvent(func(_ func(*qt.QDragEnterEvent), e *qt.QDragEnterEvent) {
		if belongs(e.QDropEvent) {
			e.AcceptProposedAction()
		} else {
			e.Ignore()
		}
	})
	tree.OnDragMoveEvent(func(base func(*qt.QDragMoveEvent), e *qt.QDragMoveEvent) {
		if belongs(e.QDropEvent) {
			base(e)
			if folder, ok := target(e.QDropEvent); ok {
				mark("folder:" + folder)
				e.AcceptProposedAction()
				return
			}
		}
		mark("")
		e.Ignore()
	})
	tree.OnDragLeaveEvent(func(base func(*qt.QDragLeaveEvent), e *qt.QDragLeaveEvent) {
		base(e)
		mark("")
	})
	tree.OnDropEvent(func(_ func(*qt.QDropEvent), e *qt.QDropEvent) {
		mark("")
		if belongs(e) {
			if folder, ok := target(e); ok {
				e.AcceptProposedAction()
				s.moveFeed(account, dragged, folder)
				return
			}
		}
		e.Ignore()
	})
}
