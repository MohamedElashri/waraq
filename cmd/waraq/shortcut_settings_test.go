package main

import (
	"path/filepath"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func checkShortcutPreferences(t *testing.T) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	opened := 0
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool {
		opened++
		return true
	})
	defer s.Delete()
	s.db = db
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	open := func() func(class, name string) *qt.QWidget {
		t.Helper()
		s.showSettings()
		events()
		d := qt.QApplication_ActiveModalWidget()
		if d == nil || d.WindowTitle() != "Settings" {
			t.Fatal("expected Settings")
		}
		find := func(class, name string) *qt.QWidget {
			t.Helper()
			nodes := d.Children()
			for len(nodes) > 0 {
				node := nodes[0]
				nodes = append(nodes[1:], node.Children()...)
				if node.Inherits(class) {
					w := qt.UnsafeNewQWidget(node.UnsafePointer())
					if w.AccessibleName() == name {
						return w
					}
					if class == "QPushButton" && qt.UnsafeNewQPushButton(node.UnsafePointer()).Text() == name {
						return w
					}
				}
			}
			t.Fatalf("missing %s %q", class, name)
			return nil
		}
		categories := qt.UnsafeNewQListWidget(find("QListWidget", "Settings categories").UnsafePointer())
		for i := 0; i < categories.Count(); i++ {
			if categories.Item(i).Text() == "Shortcuts" {
				categories.SetCurrentRow(i)
				return find
			}
		}
		t.Fatal("missing Shortcuts category")
		return nil
	}
	widget := open()
	original := qt.UnsafeNewQKeySequenceEdit(widget("QKeySequenceEdit", "Open original in browser").UnsafePointer())
	sync := qt.UnsafeNewQKeySequenceEdit(widget("QKeySequenceEdit", "Sync now").UnsafePointer())
	page := qt.UnsafeNewQKeySequenceEdit(widget("QKeySequenceEdit", "Scroll or go to next unread").UnsafePointer())
	buttons := qt.UnsafeNewQDialogButtonBox(widget("QDialogButtonBox", "").UnsafePointer())
	apply := buttons.Button(qt.QDialogButtonBox__Apply)
	if !original.IsVisible() || original.KeySequence().ToString() != "O" || apply.IsEnabled() {
		t.Fatal("expected the default displayed on an unchanged shortcuts page")
	}
	set := func(editor *qt.QKeySequenceEdit, key string) {
		sequence := qt.NewQKeySequence7(key, qt.QKeySequence__PortableText)
		defer sequence.Delete()
		editor.SetKeySequence(sequence)
	}
	for _, conflict := range []string{"J", "Ctrl+C", "Ctrl+K, X"} {
		set(original, conflict)
		if apply.IsEnabled() {
			t.Fatalf("shortcut conflict %q was accepted", conflict)
		}
	}
	original.SetFocus()
	for _, event := range []qt.QEvent__Type{qt.QEvent__KeyPress, qt.QEvent__KeyRelease} {
		e := qt.NewQKeyEvent3(event, int(qt.Key_X), qt.NoModifier, "x")
		qt.QCoreApplication_SendEvent(original.QObject, e.QEvent)
		e.Delete()
	}
	waitForGUI(t, apply.IsEnabled)
	sync.Clear()
	set(page, "V")
	if !apply.IsEnabled() || s.shortcutLabel("open-original") != "O" {
		t.Fatal("shortcut drafts must wait for Apply")
	}
	apply.Click()
	if apply.IsEnabled() || s.shortcutLabel("open-original") != "X" || s.shortcutLabel("sync") != "Unassigned" ||
		!strings.Contains(s.original.ToolTip(), "(X)") {
		t.Fatal("Apply did not update shortcut actions, tooltips and help")
	}
	lib, err := db.Restore(t.Context())
	if key, cleared := lib.View.Workspace.Shortcuts["sync"]; err != nil ||
		lib.View.Workspace.Shortcuts["open-original"] != "X" || !cleared || key != "" {
		t.Fatalf("shortcuts were not saved: keys=%v error=%v", lib.View.Workspace.Shortcuts, err)
	}
	buttons.Button(qt.QDialogButtonBox__Ok).Click()
	events()
	key := func(widget *qt.QWidget, code qt.Key, text string) {
		e := qt.NewQKeyEvent3(qt.QEvent__KeyPress, int(code), qt.NoModifier, text)
		defer e.Delete()
		qt.QCoreApplication_SendEvent(widget.QObject, e.QEvent)
		events()
	}
	s.search.SetFocus()
	key(s.search.QWidget, qt.Key_X, "x")
	if opened != 0 || s.search.Text() != "x" {
		t.Fatal("an article shortcut interrupted text input")
	}
	s.search.Clear()
	s.ActivateWindow()
	s.list.SetFocus()
	events()
	key(s.list.QWidget, qt.Key_O, "o")
	if opened != 0 {
		t.Fatal("the old article shortcut still triggers")
	}
	key(s.list.QWidget, qt.Key_X, "x")
	if opened != 1 {
		t.Fatalf("the new article shortcut did not trigger: opened=%d list focused=%t original enabled=%t shortcut=%s",
			opened, s.list.HasFocus(), s.original.IsEnabled(), s.shortcutLabel("open-original"))
	}
	if s.current == nil || !s.nextUnread.IsEnabled() {
		t.Fatal("expected an article that can advance to an unread article")
	}
	bar := s.view.VerticalScrollBar()
	bar.SetValue(bar.Maximum())
	before := s.current.id
	key(s.list.QWidget, qt.Key_Space, " ")
	if s.current == nil || s.current.id != before {
		t.Fatal("the old paging shortcut advanced the article")
	}
	key(s.list.QWidget, qt.Key_V, "v")
	if s.current == nil || s.current.id == before {
		t.Fatal("the remapped paging shortcut did not advance to the next unread article")
	}

	widget = open()
	qt.UnsafeNewQPushButton(widget("QPushButton", "Restore Default Shortcuts").UnsafePointer()).Click()
	if s.shortcutLabel("open-original") != "X" {
		t.Fatal("Restore Defaults changed a shortcut before Apply")
	}
	buttons = qt.UnsafeNewQDialogButtonBox(widget("QDialogButtonBox", "").UnsafePointer())
	buttons.Button(qt.QDialogButtonBox__Ok).Click()
	events()
	lib, err = db.Restore(t.Context())
	if err != nil || len(lib.View.Workspace.Shortcuts) != 0 || s.shortcutLabel("open-original") != "O" ||
		s.shortcutLabel("sync") != "F5" || s.shortcutLabel("page-or-advance") != "Space" {
		t.Fatalf("defaults were not restored: keys=%v error=%v", lib.View.Workspace.Shortcuts, err)
	}
	s.Close()
}
