package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func TestDataHomeFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, xdg := range []string{"", "relative/path"} {
		t.Setenv("XDG_DATA_HOME", xdg)
		path, err := store.Path()
		if err != nil || path != filepath.Join(home, ".local", "share", "waraq", "library.db") {
			t.Fatalf("invalid fallback: %s, %v", path, err)
		}
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("resolving the data path should not create a database")
		}
	}
}

func checkAccessibility(t *testing.T) {
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	for widget, name := range map[*qt.QWidget]string{
		s.tree.QWidget: "Library", s.search.QWidget: "Search articles", s.list.QWidget: "Articles",
		s.view.QWidget: "Article", s.smaller.QWidget: "Smaller text", s.larger.QWidget: "Larger text",
	} {
		iface := qt.QAccessible_QueryAccessibleInterface(widget.QObject)
		if iface == nil || iface.Text(qt.QAccessible__Name) != name {
			t.Errorf("missing accessible name %q", name)
		}
		if widget.FocusPolicy()&qt.TabFocus == 0 {
			t.Errorf("%s is unreachable via Tab", name)
		}
	}
	label := func() string { return s.list.Item(0).Data(int(qt.AccessibleTextRole)).ToString() }
	if !strings.HasPrefix(label(), "Taking your feeds offline, FreshRSS, ") || !strings.HasSuffix(label(), ", Unread") {
		t.Fatal("missing article title, feed or unread state")
	}
	s.tree.SetCurrentItem(s.filters[2].node)
	s.selectRow(0)
	s.star.Click()
	if !strings.HasSuffix(label(), ", Unread, starred") || s.read.Icon().CacheKey() != s.symbol("mail-unread").CacheKey() {
		t.Fatal("reading changed the unread indicator or accessible label")
	}
	s.read.Click()
	if s.read.Icon().CacheKey() != s.symbol("mail-read").CacheKey() || s.list.Item(0).IsHidden() || !strings.HasSuffix(label(), ", Read, starred") {
		t.Fatal("stale accessible label after changing flags")
	}
	s.account.Click()
	events()
	d := s.signIn
	if d.demo.IsVisible() {
		t.Fatal("demo should only be offered on the initial connection screen")
	}
	d.submit.Click()
	if !d.address.HasFocus() {
		t.Fatal("missing server address did not receive focus")
	}
	d.address.SetText("https://example.invalid")
	d.submit.Click()
	if !d.user.HasFocus() {
		t.Fatal("missing user did not receive focus")
	}
	d.user.SetText("reader")
	d.submit.Click()
	if !d.password.HasFocus() {
		t.Fatal("missing password did not receive focus")
	}
	d.Reject()
	s.Close()
}

func checkDesktopFontChange(t *testing.T) {
	t.Helper()
	original := qt.QApplication_Font()
	defer qt.QApplication_SetFont(original)
	font := qt.NewQFont5(original)
	defer font.Delete()
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Resize(850, 590)
	s.Show()
	events := func() {
		for range 3 {
			qt.QCoreApplication_ProcessEvents()
		}
	}
	events()
	for _, pt := range []int{14, 18} {
		font.SetPointSize(pt)
		qt.QApplication_SetFont(font)
		events()
		if got, want := s.list.VisualItemRect(s.list.Item(0)).Height(), s.rowHeight()+s.timelineHeadingHeight(); got != want {
			t.Fatalf("timeline at %d pt has a %dpx section row, want %d", pt, got, want)
		}
		if s.tree.VisualItemRect(s.filters[0].node).Height() < 2*s.tree.FontMetrics().Height() {
			t.Fatalf("sidebar row clipped at %d pt", pt)
		}
		s.total.SetText("1000 selected")
		events()
		if s.tools.header.Height() > s.tools.header.SizeHint().Height() {
			t.Fatalf("timeline header stretched at %d pt", pt)
		}
		if s.heading.Text() == "" || s.total.Width() < s.total.FontMetrics().HorizontalAdvance(s.total.Text()) || !s.unreadOnly.IsVisible() {
			t.Fatalf("timeline heading or selection clipped at %d pt: %q, %dpx for %q", pt, s.heading.Text(), s.total.Width(), s.total.Text())
		}
	}
	s.arrangePanes(stacked)
	s.Resize(610, 590)
	s.star.Click()
	s.setStatus("Offline. Changes saved locally. Reconnect to sync.", true)
	events()
	if !s.bulk.undo.IsVisible() || !s.status.IsVisible() || !s.status.WordWrap() || s.status.Height() < s.status.HeightForWidth(s.status.Width()) {
		t.Fatalf("wrapped status beside Undo needs %dpx, got %dpx", s.status.HeightForWidth(s.status.Width()), s.status.Height())
	}
	s.Resize(1556, 780)
	events()
	if s.StatusBar().Height() > 3*s.status.FontMetrics().Height() {
		t.Fatal("footer did not shrink after widening the window")
	}
	s.Close()
}
