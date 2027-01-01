package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"
	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func TestTimelineBidi(t *testing.T) {
	const headline = "2026 - نُسْخَةُ Qt 6.4 (Linux)"
	rtl := int(qt.AlignAbsolute|qt.AlignRight) | int(qt.TextForceRightToLeft)
	ltr := int(qt.AlignAbsolute|qt.AlignLeft) | int(qt.TextForceLeftToRight)
	if rowTextFlags(headline)&rtl != rtl || rowTextFlags("Linux - "+headline)&ltr != ltr {
		t.Fatal("mixed timeline text should follow the paragraph's first strong character")
	}
	// The shaping limit falls between the shadda and fatha.
	prefix := strings.Repeat("x", 1020)
	if got := rowText(prefix + "بَّاقٍ"); got != prefix+"\u2026" {
		t.Fatal("timeline truncation left a partially vocalized letter")
	}
}

func timelineAction(t *testing.T, s *shell, labels ...string) *qt.QAction {
	t.Helper()
	menu := s.timelineMenu
	menu.AboutToShow()
	for i, label := range labels {
		var found *qt.QAction
		for _, a := range menu.Actions() {
			if a.Text() == label {
				found = a
				break
			}
		}
		if found == nil {
			t.Fatalf("missing timeline action %s", label)
		}
		if i == len(labels)-1 {
			return found
		}
		menu = qt.QMenu_MenuInAction(found)
	}
	t.Fatal("missing label")
	return nil
}

func checkTimelineOptions(t *testing.T) {
	t.Helper()
	// Exercise Qt's incremental layout while switching order and revisiting.
	samples := sampleLibrary()
	// Keep enough rows below the anchor even with the integrated header.
	last := len(samples) - 1
	samples = append(samples, samples[last])
	samples[last].id = "extra"
	samples[last].published = samples[last].published.Add(1)
	samples[1].html += strings.Repeat("<p>Some more text that must wrap across several lines to make the maximum scroll range depend on layout.</p>", 450)
	s := newShell(samples, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Resize(920, 500)
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()
	if s.timeline != defaultTimeline() || !timelineAction(t, s, "Excerpt Lines", "2 Lines").IsChecked() || !timelineAction(t, s, "Show Feed Icons").IsChecked() {
		t.Fatal("unexpected default timeline")
	}
	s.selectRow(1)
	bar := s.view.VerticalScrollBar()
	bar.SetValue(174)
	initial := s.rowHeight()
	scroll := s.list.VerticalScrollBar()
	anchor := s.list.Item(1)
	scroll.SetValue(scroll.Value() + s.timelineArticleTop(anchor) + 12)
	events()
	timelineAction(t, s, "Row Density", "Compact").Trigger()
	events()
	if s.rowHeight() >= initial || s.timelineArticleTop(anchor) != -12 || s.list.VisualItemRect(anchor).Bottom()-s.timelineArticleTop(anchor)+1 != s.rowHeight() {
		t.Fatal("compact rows lost scroll anchor or kept old heights")
	}
	timelineAction(t, s, "Excerpt Lines", "None").Trigger()
	events()
	if s.timeline.Excerpts != 0 || s.rowHeight() >= 3*s.list.FontMetrics().Height() {
		t.Fatal("excerpt lines did not collapse")
	}
	timelineAction(t, s, "Oldest First").Trigger()
	events()
	if s.current.id != "lake" || s.current.read || s.items[0].id != "pier" || s.list.CurrentRow() != len(s.items)-2 || bar.Value() != 174 || s.back.IsEnabled() {
		t.Fatal("sorting lost the current article, changed history or reset the reader")
	}
	s.refresh.Click()
	if s.items[len(s.items)-1].id != "arrival" || s.current.id != "lake" {
		t.Fatal("new article appeared at the wrong end")
	}
	originalMax, originalWidth := bar.Maximum(), s.view.Viewport().Width()
	s.step(1)
	if s.current.id != "offline" {
		t.Fatal("navigation ignored display order")
	}
	s.back.Trigger()
	if s.current.id != "lake" || bar.Value() != 174 {
		t.Fatalf("history lost position after changing order: id=%q scroll=%d max=%d (was %d) width=%d (was %d) saved=%+v", s.current.id, bar.Value(), bar.Maximum(), originalMax, s.view.Viewport().Width(), originalWidth, s.positions["lake"])
	}
	oldest := s.items[0].published
	s.load(mergePage(s.items, []article{
		{id: "early", name: "Early", published: oldest.Add(-1)},
		{id: "same", name: "Same", published: oldest},
		{id: "lake", name: "Duplicate"},
	}))
	if s.items[0].id != "early" || s.items[1].id != "pier" || s.items[2].id != "same" || s.current.id != "lake" || !s.current.read || s.current.name == "Duplicate" || bar.Value() != 174 {
		t.Fatal("paging lost oldest-first order, tie-break or current article")
	}
	s.search.SetText("lake")
	timelineAction(t, s, "Row Density", "Spacious").Trigger()
	timelineAction(t, s, "Excerpt Lines", "3 Lines").Trigger()
	if s.rowHeight() <= initial || s.search.Text() != "lake" || s.list.Item(s.list.CurrentRow()).IsHidden() {
		t.Fatal("spacious layout changed filter or selection")
	}
	timelineAction(t, s, "Restore Timeline Defaults").Trigger()
	if s.timeline != defaultTimeline() || s.items[0].id != "arrival" || s.current.id != "lake" || s.search.Text() != "lake" || bar.Value() != 174 {
		t.Fatal("reset changed reading state")
	}
	s.Close()
}

func checkFeedIcons(t *testing.T) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	const root = "https://example.invalid"
	subs := []freshrss.Subscription{
		{ID: "a", Title: "Journal", IconURL: root + "/f.php?h=a"},
		{ID: "b", Title: "Journal", IconURL: root + "/f.php?h=b"},
		{ID: "c", Title: "Third", IconURL: root + "/f.php?h=a"},
		{ID: "d", Title: "Fourth", IconURL: root + "/f.php?h=bad"},
	}
	lib, err := db.Import(t.Context(), root+"/api/greader.php", "reader", subs, []store.Article{
		{ID: "first", FeedID: "a", Published: 2, HTML: "One"}, {ID: "second", FeedID: "b", Published: 1, HTML: "Two"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	client, err := freshrss.Login(t.Context(), testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/greader.php/accounts/ClientLogin":
			writeResponse(t, w, "Auth=fixture")
		case "/api/greader.php/reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "/api/greader.php/reader/api/0/tag/list":
			writeResponse(t, w, `{"tags":[]}`)
		case "/f.php":
			requests.Add(1)
			w.Header().Set("Content-Type", "image/png")
			id := r.URL.Query().Get("h")
			if id == "bad" {
				writeResponse(t, w, "broken")
				return
			}
			pic := image.NewRGBA(image.Rect(0, 0, 16, 16))
			c := color.RGBA{R: 253, A: 255}
			if id == "b" {
				c = color.RGBA{G: 253, A: 255}
			}
			pic.SetRGBA(0, 0, c)
			var data bytes.Buffer
			if e := png.Encode(&data, pic); e != nil {
				t.Error(e)
			}
			if _, e := w.Write(data.Bytes()); e != nil {
				t.Error(e)
			}
		default:
			t.Error("unexpected request")
		}
	}), root, "reader", "")
	if err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	wait := func() { t.Helper(); waitForGUI(t, func() bool { return s.stopIcons == nil && !s.pictures.clearing }) }
	s.showLibrary(lib)
	wait()
	if requests.Load() != 0 || len(s.feedIcons) != 4 {
		t.Fatal("offline startup lost initials or sent requests")
	}
	checkHeaderIcon(t, s, false)
	toggle := timelineAction(t, s, "Show Feed Icons")
	toggle.Trigger()
	s.connected(&session{client: client, initial: lib})
	wait()
	if len(s.feedIcons) != 0 || requests.Load() != 0 {
		t.Fatal("hidden icons were loaded")
	}
	s.openArticleFind()
	s.find.entry.SetText("One")
	toggle.Trigger()
	fallback := s.feedIcons["d"].CacheKey()
	wait()
	check := func() {
		t.Helper()
		checkHeaderIcon(t, s, true)
		for _, f := range s.filters {
			id, ok := strings.CutPrefix(f.key, "feed:")
			if ok && f.node.Icon(0).CacheKey() != s.feedIcons[id].CacheKey() {
				t.Fatal("sidebar icon differs from timeline")
			}
		}
		size := qt.NewQSize2(16, 16)
		defer size.Delete()
		pixel := func(id string) *qt.QColor { return s.feedIcons[id].Pixmap3(size, 1).ToImage().PixelColor(0, 0) }
		if pixel("a").Red() != 253 || pixel("b").Green() != 253 || pixel("c").Red() != 253 || requests.Load() != 3 {
			t.Fatalf("incorrect feed identity or download count %d", requests.Load())
		}
	}
	check()
	cursor := s.view.TextCursor()
	defer releaseCursor(cursor)
	if cursor.SelectedText() != "One" || s.current.read {
		t.Fatal("loading the header icon lost the active find match or marked a preview read")
	}
	s.closeArticleFind()
	if s.feedIcons["d"].CacheKey() != fallback {
		t.Fatal("malformed icon replaced initial")
	}
	cached := s.feedIcons["a"].CacheKey()
	s.refreshInitials()
	if s.feedIcons["a"].CacheKey() != cached || s.feedIcons["d"].CacheKey() == fallback {
		t.Fatal("refreshing local initials should leave downloaded icons intact")
	}
	check()
	timelineAction(t, s, "Oldest First").Trigger()
	timelineAction(t, s, "Excerpt Lines", "None").Trigger()
	if !s.Close() {
		t.Fatal("could not save timeline")
	}
	saved, err := db.Restore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	offline := newShell(nil, func(*qt.QUrl) bool { return false })
	defer offline.Delete()
	offline.db = db
	offline.showLibrary(saved)
	s = offline
	wait()
	check()
	if !s.timeline.OldestFirst || s.timeline.Excerpts != 0 || s.items[0].id != "second" || s.current.id != "first" || s.current.read {
		t.Fatal("offline restore changed preferences or preview")
	}
	toggle = timelineAction(t, s, "Show Feed Icons")
	toggle.Trigger()
	checkHeaderIcon(t, s, false)
	toggle.Trigger()
	wait()
	check()
	s.clearImages()
	wait()
	checkHeaderIcon(t, s, false)
	if s.feedIcons["a"].CacheKey() == s.feedIcons["c"].CacheKey() || requests.Load() != 3 {
		t.Fatal("clear failed to restore initials")
	}
	offline.Close()
}
