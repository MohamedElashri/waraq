package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func (s *shell) pendingStatus() {
	c := s.session
	n := 0
	if c != nil {
		n = len(c.pending)
	}
	a := s.pendingButton.DefaultAction()
	a.SetEnabled(n > 0 && !s.bulk.saving)
	a.SetIconText(fmt.Sprintf("Pending (%d)", n))
	s.pendingButton.SetVisible(n > 0)
	if n == 0 || c.client == nil || c.failure != nil || c.syncFailure != nil || c.download != nil || c.syncing != nil || c.busy {
		return
	}
	seconds := (c.pending[0].UploadAt - time.Now().UnixMilli() + 999) / 1000
	if seconds > 0 {
		s.setStatus(fmt.Sprintf("Saved locally. Next upload in %d s.", seconds), true)
	}
}

func (s *shell) showPending() *qt.QDialog {
	c := s.session
	if c == nil || len(c.pending) == 0 || s.bulk.saving {
		return nil
	}
	d := qt.NewQDialog(s.QWidget)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Pending Changes")
	layout := qt.NewQVBoxLayout(d.QWidget)
	hint := qt.NewQLabel3("Select unsent changes to restore their previous values. Changes that may have reached FreshRSS are locked.")
	hint.SetWordWrap(true)
	layout.AddWidget(hint.QWidget)
	list := qt.NewQListWidget2()
	list.SetSelectionMode(qt.QAbstractItemView__ExtendedSelection)
	list.SetAccessibleName("Pending changes")
	layout.AddWidget(list.QWidget)
	titles := make(map[string]string, len(s.items))
	for _, a := range s.items {
		titles[a.id] = a.name
	}
	edits := slices.Clone(c.pending)
	for _, e := range edits {
		label := "Mark read"
		if e.Flag == freshrss.Starred {
			label = "Star"
			if !e.Value {
				label = "Unstar"
			}
		} else if !e.Value {
			label = "Mark unread"
		}
		if !e.Cancelable {
			label += " (locked)"
		}
		row := qt.NewQListWidgetItem7(label+" - "+titles[e.ID], list)
		if !e.Cancelable {
			row.SetFlags(qt.NoItemFlags)
		}
	}
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Close)
	cancel := buttons.AddButton2("Cancel Selected Changes", qt.QDialogButtonBox__ActionRole)
	cancel.SetEnabled(false)
	list.OnItemSelectionChanged(func() { cancel.SetEnabled(len(list.SelectedItems()) > 0) })
	buttons.OnRejected(d.Reject)
	cancel.OnClicked(func() {
		var ids []int64
		for _, row := range list.SelectedItems() {
			ids = append(ids, edits[list.Row(row)].Revision)
		}
		if c == s.session {
			s.cancelPending(ids)
		}
		d.Accept()
	})
	layout.AddWidget(buttons.QWidget)
	d.Resize(d.FontMetrics().Height()*28, d.FontMetrics().Height()*18)
	d.Open()
	return d
}

func (s *shell) cancelPending(ids []int64) {
	c := s.session
	if c == nil || s.bulk.saving || len(ids) == 0 {
		return
	}
	s.bulk.saving = true
	s.updateFlagActions()
	background(c.ctx, func(ctx context.Context) ([]store.Edit, error) { return s.db.CancelUnsent(ctx, c.account, ids) }, func(changes []store.Edit, err error) {
		s.bulk.saving = false
		if err != nil {
			s.updateActions()
			s.StatusBar().ShowMessage2("Could not cancel changes. Check local storage.", 4000)
			return
		}
		removed := map[int64]bool{}
		type pair struct{ id, flag string }
		values := map[pair]bool{}
		for _, e := range changes {
			removed[e.Revision] = true
			values[pair{e.ID, e.Flag}] = e.Value
		}
		c.pending = slices.DeleteFunc(c.pending, func(e store.Edit) bool { return removed[e.Revision] })
		if c.syncing != nil {
			c.syncing.edits = append(c.syncing.edits, changes...)
		}
		for i := range s.items {
			a := &s.items[i]
			read, r := values[pair{a.id, freshrss.Read}]
			star, t := values[pair{a.id, freshrss.Starred}]
			if r {
				a.read = read
				if a.id == s.readingID {
					s.readingID = ""
				}
			}
			if t {
				a.starred = star
			}
			if r || t {
				a.labelRow(s.list.Item(i))
			}
		}
		for i := range s.bulk.stack {
			op := &s.bulk.stack[i]
			op.ids = slices.DeleteFunc(op.ids, func(id string) bool { _, ok := values[pair{id, op.flag}]; return ok })
		}
		s.bulk.stack = slices.DeleteFunc(s.bulk.stack, func(op flagChange) bool { return len(op.ids) == 0 })
		s.update(true)
		s.runNext()
		if len(changes) != len(ids) {
			s.StatusBar().ShowMessage2("Some changes had already started syncing or were replaced.", 4000)
		}
	})
}
