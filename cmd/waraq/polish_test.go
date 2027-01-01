package main

import (
	"slices"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func TestSecondaryContrast(t *testing.T) {
	for _, pair := range [][2]int{{0, 255}, {255, 0}, {235, 35}, {115, 255}, {150, 180}} {
		f, b := pair[0], pair[1]
		fg, bg := qt.NewQColor3(f, f, f), qt.NewQColor3(b, b, b)
		ink := secondaryText(fg, bg)
		v := ink.Red()
		fg.Delete()
		bg.Delete()
		ink.Delete()
		ratio := func(level int) float64 {
			a, base := luminance(level, level, level), luminance(b, b, b)
			return (max(a, base) + 0.05) / (min(a, base) + 0.05)
		}
		if ratio(v) < min(4.5, ratio(f)) || ratio(f) > 10 && v == f {
			t.Fatalf("unreadable or unmuted secondary text: %d on %d became %d", f, b, v)
		}
	}
}

func checkReadingControls(t *testing.T) {
	t.Helper()
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Resize(1556, 910)
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	tools := &s.tools
	old := store.Workspace{ToolbarOrder: strings.Fields("sync refresh back forward previous next unread read star reader original smaller size larger mode")}
	if !slices.Equal(s.toolbarChoices(old), tools.defaults) || s.larger.IsVisible() || s.previous.IsVisible() || !s.larger.DefaultAction().IsEnabled() {
		t.Fatal("previous defaults did not adopt the reduced toolbar")
	}
	previousDefault := store.Workspace{ToolbarMigrated: true}
	for _, choice := range tools.defaults[1:] {
		previousDefault.ToolbarOrder = append(previousDefault.ToolbarOrder, choice.id)
		if choice.hidden {
			previousDefault.HiddenTools = append(previousDefault.HiddenTools, choice.id)
		}
	}
	if got := s.toolbarChoices(previousDefault); !slices.Equal(got, tools.defaults) || got[0].id != "subscribe" {
		t.Fatal("the previous default toolbar did not gain Subscribe at the start")
	}
	old.HiddenTools = []string{"star"}
	wantOrder := append(slices.Clone(old.ToolbarOrder), "subscribe")
	custom := s.toolbarChoices(old)
	s.applyToolbar(custom, false)
	events()
	if s.star.IsVisible() || !s.larger.IsVisible() || !s.previous.IsVisible() || !slices.Equal(s.workspace.ToolbarOrder, wantOrder) || !s.listPane.IsAncestorOf(s.heading.QWidget) {
		t.Fatal("custom toolbar did not retain order, buttons and local heading")
	}
	// Re-enable Star to recreate the exact Phase 12 defaults deliberately.
	for i := range custom {
		custom[i].hidden = false
	}
	s.applyToolbar(custom, false)
	s.restoreWorkspace(s.currentView())
	events()
	if !slices.Equal(s.workspace.ToolbarOrder, wantOrder) || len(s.workspace.HiddenTools) != 0 || !s.star.IsVisible() || !s.larger.IsVisible() {
		t.Fatal("explicitly restoring every toolbar command was mistaken for a legacy default")
	}
	s.applyToolbar(tools.defaults, false)
	events()
	aligned := func() {
		t.Helper()
		if !tools.bar.IsAncestorOf(s.heading.QWidget) || !s.unreadOnly.IsVisible() || !s.heading.IsVisible() || !tools.menu.IsVisible() {
			t.Fatal("missing integrated timeline controls")
		}
		if dx := tools.host.X() + tools.header.X() - s.listPane.X(); dx != 0 {
			t.Fatalf("timeline heading out of alignment by %d", dx)
		}
		if dx := s.nextUnread.X() - s.readerWidget.X(); dx < 0 || dx > 2*s.FontMetrics().Height() {
			t.Fatalf("article actions out of alignment by %d", dx)
		}
		if gap := s.read.X() - s.nextUnread.Geometry().Right() - 1; gap < 0 || gap > s.FontMetrics().Height() || tools.slots["read"].separator.IsVisible() {
			t.Fatalf("Next Unread and Mark Read should share a group, gap %d", gap)
		}
	}
	aligned()
	if !s.unreadOnly.IsCheckable() || s.unreadOnly.AccessibleName() != "Unread only" ||
		s.unreadOnly.FocusPolicy()&qt.TabFocus == 0 || s.unreadOnly.ToolTip() == "" {
		t.Fatal("missing accessible unread filter")
	}
	library := qt.UnsafeNewQToolButton(tools.bar.WidgetForAction(tools.library).UnsafePointer())
	if !library.IsVisible() || !library.IsChecked() || !strings.Contains(library.ToolTip(), "F9") ||
		library.AccessibleName() == "" || library.FocusPolicy()&qt.TabFocus == 0 {
		t.Fatal("missing accessible library toggle")
	}
	widths := s.splitter.Sizes()
	library.Click()
	events()
	if s.libraryPane.IsVisible() || s.showLibraryAction.IsChecked() || !s.listPane.IsAncestorOf(s.heading.QWidget) {
		t.Fatal("library button did not update F9 state and keep heading with timeline")
	}
	s.showLibraryAction.Trigger()
	events()
	if !library.IsChecked() || !s.libraryPane.IsVisible() || !slices.Equal(widths, s.splitter.Sizes()) {
		t.Fatal("F9 did not restore pane widths and toggle state")
	}
	aligned()
	for _, id := range []string{"read", "star", "reader", "original", "unread", "mode"} {
		b := tools.slots[id].button
		if !b.IsVisible() || b.AccessibleName() == "" || b.ToolTip() == "" ||
			(b.ToolButtonStyle() == qt.ToolButtonIconOnly) == b.Icon().IsNull() {
			t.Errorf("%s requires a compact named icon or a text fallback", id)
		}
	}
	s.focusAction.Trigger()
	events()
	if s.heading.IsVisible() || library.IsVisible() {
		t.Fatal("navigation controls remained visible in reading mode")
	}
	s.focusAction.Trigger()
	events()
	aligned()
	s.unreadOnly.SetFocus()
	s.Resize(850, 590)
	events()
	if !s.unreadOnly.HasFocus() || !s.listPane.IsAncestorOf(s.heading.QWidget) || !s.search.IsVisible() || !tools.menu.IsVisible() {
		t.Fatal("narrow fallback lost timeline focus or pinned controls")
	}
	s.list.SetFocus()
	if s.StatusBar().IsVisible() || !s.account.IsVisible() {
		t.Fatal("sample startup should offer Connect without a footer")
	}
	s.StatusBar().ShowMessage("Activity")
	if !s.StatusBar().IsVisible() {
		t.Fatal("missing transient feedback")
	}
	s.StatusBar().ClearMessage()
	if s.StatusBar().IsVisible() {
		t.Fatal("footer did not close")
	}
	s.star.Click()
	events()
	for button, expected := range map[*qt.QToolButton]string{s.star: "Unstar", s.read: "Mark Read", s.nextUnread: "Next Unread", tools.menu: "Application menu"} {
		if button.AccessibleName() != expected || button.ToolTip() == "" || button.FocusPolicy()&qt.TabFocus == 0 {
			t.Fatalf("missing accessible command %q", expected)
		}
	}
	if !s.bulk.undo.IsVisible() {
		t.Fatal("no contextual Undo")
	}
	if s.star.ToolTip() != "Unstar (S)" || s.read.ToolTip() != "Mark Read (M)" {
		t.Fatal("toolbar hints did not match the current flag commands")
	}
	s.bulk.undoTimer.Stop()
	s.updateUndo()
	if s.StatusBar().IsVisible() || !s.bulk.undo.DefaultAction().IsEnabled() {
		t.Fatal("timing out the footer must retain Undo")
	}
	s.bulk.undo.DefaultAction().Trigger()
	if len(s.bulk.stack) != 0 || s.items[0].starred {
		t.Fatal("hidden Undo failed")
	}
	s.setStatus("Sync failed", true)
	s.StatusBar().ShowMessage("Activity")
	s.StatusBar().ClearMessage()
	if !s.status.IsVisible() || s.accountSummary.Text() != "Sync failed" {
		t.Fatal("transient message swallowed the sync error")
	}
	s.Close()

	// At wide sizes the restored reader has nonzero viewport margins.
	w := newShell(nil, func(*qt.QUrl) bool { return false })
	defer w.Delete()
	w.Resize(1800, 900)
	w.showLibrary(store.Library{
		ID: 1, View: store.View{Workspace: store.Workspace{Layout: mirrored, CompactToolbar: true}},
		Articles: []store.Article{{ID: "wide", Title: "Wide", HTML: "<p>" + strings.Repeat("Long text to wrap. ", 20) + "</p>"}},
	})
	events()
	margins := w.view.ViewportMargins()
	if margins.Left() <= 0 || w.view.HorizontalScrollBar().Maximum() != 0 {
		t.Fatalf("restored wide column: margin %d, viewport %d, document %g, overflow %d", margins.Left(), w.view.Viewport().Width(), w.view.Document().TextWidth(), w.view.HorizontalScrollBar().Maximum())
	}
	if w.account.IsVisible() || w.StatusBar().IsVisible() || !w.tools.offline.IsVisible() || !strings.Contains(w.accountSummary.Text(), "1 cached") {
		t.Fatal("idle offline library should have a toolbar indicator and account summary")
	}
	w.Close()
}
