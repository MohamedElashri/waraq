package main

import (
	"context"
	"fmt"
	"image"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func checkSearchOptions(t *testing.T) {
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { t.Fatal("unexpected external action"); return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	s.tree.SetCurrentItem(s.filters[1].node)
	if !strings.Contains(s.search.PlaceholderText(), "Today") || s.searchIcon.Icon().IsNull() {
		t.Fatal("search scope is missing")
	}
	width := s.search.Width()
	s.search.SetFocus()
	events()
	if s.search.Width() <= width || !s.search.HasFrame() {
		t.Fatalf("focused search did not expand: %d to %d", width, s.search.Width())
	}
	for i := range 12 {
		s.search.SetText(fmt.Sprintf("test %d", i))
		s.search.EditingFinished()
	}
	s.search.SetText(" TEST 4 ")
	s.search.EditingFinished()
	if len(s.recentSearches) != 10 || s.recentSearches[0] != "TEST 4" || slices.Contains(s.recentSearches, "test 4") || slices.Contains(s.recentSearches, "test 1") {
		t.Fatalf("recent searches: %v", s.recentSearches)
	}
	s.search.Clear()
	event := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(qt.Key_Down), qt.AltModifier)
	defer event.Delete()
	qt.QCoreApplication_SendEvent(s.search.QObject, event.QEvent)
	events()
	if !s.searchOptions.IsVisible() || s.recentActions[1].Text() != "test 11" {
		t.Fatal("Alt+Down did not open recent searches")
	}
	s.searchOptions.Close()
	s.recentActions[1].Trigger()
	if s.search.Text() != "test 11" || !s.empty.IsVisible() || !s.emptyAction.IsVisible() || s.emptyAction.Text() != "Clear Search" {
		t.Fatal("recent query did not show the empty result")
	}
	s.emptyAction.Click()
	if s.search.Text() != "" || !s.list.IsVisible() || !s.list.HasFocus() {
		t.Fatal("empty search action did not return to the timeline")
	}
	s.searchOptions.AboutToShow()
	actions := s.searchOptions.Actions()
	actions[1].Trigger()
	if !s.unreadOnly.IsChecked() {
		t.Fatal("quick filter did not reuse the timeline filter")
	}
	actions[0].Trigger()
	if s.active != 0 || s.unreadOnly.IsChecked() || s.current.read {
		t.Fatal("search all changed flags or failed to reset scope")
	}
	actions[len(actions)-1].Trigger()
	if len(s.recentSearches) != 0 || s.recentActions[0].Text() != "" {
		t.Fatal("clearing recent searches left old terms in the menu")
	}
	s.Resize(600, 480)
	// Give the menu room to grow to the left without hitting the screen edge.
	screen := s.Screen().AvailableGeometry()
	s.Move(screen.Left()+4*s.FontMetrics().Height(), screen.Top()+10)
	s.search.SetFocus()
	s.search.SetText(strings.Repeat("long query ", 12))
	s.search.EditingFinished()
	events()
	corner := s.search.MapToGlobalWithQPoint(s.search.Rect().BottomRight())
	if corner.X() > screen.Right()-8 {
		s.Move(s.X()+screen.Right()-8-corner.X(), s.Y())
		events()
		corner = s.search.MapToGlobalWithQPoint(s.search.Rect().BottomRight())
	}
	s.searchIcon.Trigger()
	events()
	if popup := s.searchOptions.FrameGeometry(); !s.search.HasFrame() || !s.searchOptions.IsVisible() ||
		popup.Right() != corner.X() || popup.Top() != corner.Y()+1 {
		t.Fatalf("wide recent searches must open below the expanded field and stay inside its right edge: framed=%t visible=%t popup=%d,%d-%d,%d field right=%d bottom=%d",
			s.search.HasFrame(), s.searchOptions.IsVisible(), popup.Left(), popup.Top(), popup.Right(), popup.Bottom(), corner.X(), corner.Y())
	}
	escape := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(qt.Key_Escape), qt.AltModifier)
	defer escape.Delete()
	qt.QCoreApplication_SendEvent(s.searchOptions.QObject, escape.QEvent)
	events()
	if s.searchOptions.IsVisible() || s.search.Text() == "" {
		t.Fatal("Escape with a retained Alt modifier should dismiss only the search popup")
	}
	s.search.Clear()
	s.connected(&session{initial: store.Library{ID: 1}})
	s.search.SetText("temporary query")
	s.search.EditingFinished()
	s.searchOptions.AboutToShow()
	s.accountAction()
	if len(s.recentSearches) != 0 || s.recentActions[0].Text() != "" || s.search.Text() != "" {
		t.Fatal("account search survived disconnect")
	}
	s.Close()
}

func checkShare(t *testing.T) {
	const link = "https://example.org/a(b)?v=1&b=two+words#top"
	var drafts []string
	s := newShell([]article{{id: "a", name: "A [link]\n& more", original: link}, {id: "b", original: "file:///tmp/no"}}, func(u *qt.QUrl) bool {
		drafts = append(drafts, string(u.ToEncoded()))
		return true
	})
	defer s.Delete()
	s.Show()
	qt.QCoreApplication_ProcessEvents()
	button := s.tools.bar.WidgetForAction(s.tools.share)
	if !button.IsEnabled() || !button.IsVisible() || button.AccessibleName() != "Share article" || !slices.ContainsFunc(s.articleMenu.Actions(), func(a *qt.QAction) bool { return a.Text() == "Share" }) {
		t.Fatal("missing share menu or toolbar action")
	}
	run := func(text string) {
		t.Helper()
		for _, action := range s.share.Actions() {
			if action.Text() == text {
				action.Trigger()
				return
			}
		}
		t.Fatalf("missing action %s", text)
	}
	run("Copy Title and Link")
	if qt.QGuiApplication_Clipboard().Text() != "A [link] & more\n"+link {
		t.Fatal("unexpected title and URL")
	}
	run("Copy Markdown Link")
	if qt.QGuiApplication_Clipboard().Text() != "[A \\[link\\] & more](<"+link+">)" || len(drafts) != 0 {
		t.Fatal("incorrect Markdown or external action on copy")
	}
	run("Email Link...")
	if len(drafts) != 1 || s.current.read {
		t.Fatal("email should request one draft without marking read")
	}
	u, err := url.Parse(drafts[0])
	if err != nil || u.Scheme != "mailto" || u.Opaque != "" || u.Query().Get("subject") != "A [link] & more" || u.Query().Get("body") != link || len(u.Query()) != 2 {
		t.Fatal("email draft changed link, subject or recipients")
	}
	s.selectRow(1)
	if s.share.MenuAction().IsEnabled() || button.IsEnabled() {
		t.Fatal("share enabled for a local URL")
	}
	s.Close()
}

type testPortal struct {
	dbus.BusObject
	version uint32
	request []any
}

func (p *testPortal) CallWithContext(_ context.Context, method string, _ dbus.Flags, args ...any) *dbus.Call {
	switch method {
	case "org.freedesktop.DBus.Properties.Get":
		return &dbus.Call{Body: []any{dbus.MakeVariant(p.version)}}
	case "org.freedesktop.portal.OpenURI.OpenURI":
		p.request = args
	}
	return &dbus.Call{}
}

func TestLinkChooser(t *testing.T) {
	const link = "https://example.org/article"
	p := &testPortal{version: 2}
	if requestChooser(t.Context(), p, link) == nil || p.request != nil {
		t.Fatal("old portal could launch an app without asking")
	}
	p.version = 3
	if err := requestChooser(t.Context(), p, link); err != nil || len(p.request) != 3 || p.request[1] != link || p.request[2].(map[string]dbus.Variant)["ask"].Value() != true {
		t.Fatal("expected explicit chooser with article URL")
	}
}

func checkReadingContinuity(t *testing.T) {
	items := make([]article, 48)
	for i := range items {
		items[i] = article{id: fmt.Sprint(i), name: fmt.Sprintf("Article %d", i), feed: "Feed"}
	}
	s := newShell(items, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	s.tree.SetCurrentItem(s.filters[2].node)
	events()
	bar := s.list.VerticalScrollBar()
	offset := 7*s.rowHeight() + 11
	bar.SetValue(offset)
	s.selectRow(7)
	events()
	if bar.Value() != offset || s.list.Row(s.list.ItemAt2(0, 0)) != 7 || s.current.id != "7" || s.current.read {
		t.Fatalf("lost position while reading top row: offset %d want %d", bar.Value(), offset)
	}
	s.selectRow(3)
	events()
	if !s.items[7].read || s.current.read || !s.list.Item(7).IsHidden() || s.list.Item(3).IsHidden() || s.list.VisualItemRect(s.list.Item(8)).Top() != -11 {
		t.Fatal("removing an earlier row shifted visible content")
	}
	resets := 0
	s.list.Model().OnModelReset(func() { resets++ })
	updated := slices.Clone(s.items)
	updated[8].starred = true
	s.load(updated)
	events()
	if resets != 0 || !strings.Contains(s.list.Item(8).Data(int(qt.AccessibleTextRole)).ToString(), "starred") {
		t.Fatal("flag refresh rebuilt the model or lost accessibility state")
	}
	s.markAllRead()
	if s.empty.IsVisible() || s.list.CurrentRow() != 3 || s.bulk.unread != 0 || s.bulk.matches != 1 || s.current == nil {
		t.Fatal("Mark All Read must keep just the current article in Unread")
	}
	current := s.current
	s.focusAction.SetChecked(true)
	s.focusAction.SetChecked(false)
	events()
	if !s.list.HasFocus() || s.current != current || s.list.CurrentRow() != 3 {
		t.Fatal("exiting reading mode lost the last selected article")
	}
	s.tree.SetCurrentItem(s.filters[0].node)
	s.tree.SetCurrentItem(s.filters[2].node)
	if !s.empty.IsVisible() || !strings.Contains(s.empty.Text(), "caught up") || s.current != nil {
		t.Fatal("returning to Unread should show the caught-up message")
	}
	// Unstarring the last starred article still leaves the reader open
	// with an empty timeline. Reading mode must return focus to the reader.
	s.tree.SetCurrentItem(s.filters[3].node)
	s.star.Click()
	events()
	if !s.empty.IsVisible() || s.current == nil || s.current.id != "8" {
		t.Fatal("unstarring the last article should keep only the reader open")
	}
	current = s.current
	s.focusAction.SetChecked(true)
	s.focusAction.SetChecked(false)
	events()
	if !s.view.HasFocus() || s.current != current {
		t.Fatal("exiting reading mode with an empty timeline must keep article shortcuts active")
	}
	next := slices.Clone(items)
	next[0].name = "Replacement title"
	s.resetLibrary(nil, next, store.View{Article: next[0].id})
	if row := s.list.Item(0); row.Text() != next[0].name || row.ToolTip() != next[0].name ||
		!strings.Contains(row.Data(int(qt.AccessibleTextRole)).ToString(), next[0].name) {
		t.Fatal("replacing the library retained a stale timeline label")
	}
	s.Close()

	body := "<p><img src='https://example.org/p.png' alt='Picture'></p>" + strings.Repeat("<p>Some text</p>", 20) + "<p>Anchor text</p>" + strings.Repeat("<p>After</p>", 50)
	v := newShell([]article{{id: "article", name: "Photos", html: body}}, func(*qt.QUrl) bool { return false })
	defer v.Delete()
	v.Show()
	events()
	y := func() int {
		cursor := v.view.Document().Find("Anchor text")
		defer releaseCursor(cursor)
		return v.view.CursorRect(cursor).Top()
	}
	v.view.VerticalScrollBar().SetValue(y() - 8)
	before := y()
	v.pictures.page.loaded[0] = qtImage(image.NewRGBA(image.Rect(0, 0, 320, 350)))
	v.redrawImages()
	events()
	if y() != before || !strings.Contains(v.view.ToPlainText(), "\ufffc") {
		t.Fatalf("loading a photo shifted the visible line from %d to %d", before, y())
	}
	padding := v.view.Document().DocumentMargin()
	v.splitter.SetSizes([]int{340, 480, 340})
	events()
	// readerPane coalesces image resizing on a timer after a splitter drag.
	waitForGUI(t, func() bool { return v.view.HorizontalScrollBar().Maximum() == 0 })
	if v.view.Document().DocumentMargin() >= padding || v.view.HorizontalScrollBar().Maximum() != 0 {
		t.Fatal("narrow reader did not reclaim space for the article")
	}
	v.Close()
}

func checkSavedSearch(t *testing.T) {
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	now := time.Now()
	v := store.SavedSearch{Name: "Weekly", Scope: "all", Query: "Brief", Filter: store.SearchFilter{Starred: true, Days: 7, ReadOnly: true}}
	lib := store.Library{ID: 1, View: store.View{Saved: []store.SavedSearch{v}}, Articles: []store.Article{
		{ID: "a", Title: "Brief", Read: true, Starred: true, Published: now.Unix()},
		{ID: "b", Title: "Brief", Starred: true, Published: now.Unix()},
		{ID: "c", Title: "Brief", Read: true, Starred: true, Published: now.AddDate(0, 0, -8).Unix()},
	}}
	s.showLibrary(lib)
	for i := range s.tree.TopLevelItemCount() {
		if n := s.tree.TopLevelItem(i); n.Text(0) == "Weekly" {
			s.tree.SetCurrentItem(n)
		}
	}
	if s.bulk.matches != 1 || s.current.id != "a" || s.currentView().Filter != v.Filter {
		t.Fatal("saved search did not restore its filters")
	}
	updated := append(slices.Clone(s.items), article{id: "new", name: "Brief", read: true, starred: true, published: now})
	s.load(updated)
	if s.bulk.matches != 2 {
		t.Fatal("saved results did not refresh")
	}
	s.removeSearch(0)
	s.clearQuery()
	if len(s.currentView().Saved) != 0 || s.bulk.matches != 4 {
		t.Fatal("could not clear filters or remove search")
	}
	s.Close()
}
