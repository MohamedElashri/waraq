package main

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func checkTimelineRows(t *testing.T) {
	checkTimelineSections(t)
	checkTimelineThumbnails(t)
	checkReadHeadline(t)
	font := qt.NewQFont()
	defer font.Delete()
	font.SetBold(true)
	fm := qt.NewQFontMetrics(font)
	defer fm.Delete()

	const long = "Report Report Report Report Report"
	width := fm.HorizontalAdvance("Report R\u2026")
	for excerpts, want := range []int{1, 2, 3, 3} {
		lines := rowLines(fm, long, width, excerpts+1)
		if len(lines) != want || strings.Join(lines, " ") != long {
			t.Fatalf("%d excerpt lines yielded headline %q, want %d whole-word lines", excerpts, lines, want)
		}
		if got := rowLines(fm, "Report", width, excerpts+1); len(got) != 1 || got[0] != "Report" {
			t.Fatalf("short headline consumed extra lines: %q", got)
		}
	}
	for _, line := range rowLines(fm, strings.Repeat("\u754c", 500), width, 3) {
		if !utf8.ValidString(line) {
			t.Fatal("wrapping split a multibyte character")
		}
	}
	const identifier = "CVE-2026-123456"
	lines := rowLines(fm, "See "+identifier, fm.HorizontalAdvance(identifier)+1, 2)
	if len(lines) != 2 || lines[0] != "See" || lines[1] != identifier {
		t.Fatalf("split an identifier that fits on the next line: %q", lines)
	}
	lines = rowLines(fm, "See "+identifier+" today", fm.HorizontalAdvance(identifier)+1, 3)
	if len(lines) != 3 || lines[1] != identifier || lines[2] != "today" {
		t.Fatalf("reserved ellipsis space on a wrapped line: %q", lines)
	}

	font.SetPointSize(14)
	font.SetBold(false)
	headline := rowHeadline(font)
	defer headline.Delete()
	if headline.PointSizeF() <= font.PointSizeF() || headline.Weight() <= font.Weight() {
		t.Fatal("the headline should be larger and heavier than the desktop font")
	}
	caption := rowCaption(font)
	defer caption.Delete()
	if caption.PointSizeF() >= font.PointSizeF() || font.PointSize() != 14 {
		t.Fatal("caption must be smaller and leave the headline font intact")
	}
	font.SetPixelSize(18)
	pixelHeadline := rowHeadline(font)
	defer pixelHeadline.Delete()
	if pixelHeadline.PixelSize() <= font.PixelSize() {
		t.Fatal("pixel-sized headline lost its emphasis")
	}
	pixelCaption := rowCaption(font)
	defer pixelCaption.Delete()
	if pixelCaption.PixelSize() <= 0 || pixelCaption.PixelSize() >= font.PixelSize() || font.PixelSize() != 18 {
		t.Fatal("pixel-sized desktop font lost the timeline hierarchy")
	}

	palette := qt.NewQPalette()
	defer palette.Delete()
	accent := qt.NewQColor2(qt.Blue)
	defer accent.Delete()
	palette.SetColor2(qt.QPalette__Highlight, accent)
	swatch := func(title, id string) uint {
		icon := feedIcon(title, id, font, palette, 48, 1)
		// Sample above the text and away from the rounded corners.
		return icon.PixmapWithExtent(48).ToImage().Pixel(24, 2)
	}
	a := swatch("Journal", "feed/1")
	if a == swatch("Journal", "feed/2") || a != swatch("Renamed", "feed/1") {
		t.Fatal("local feed colors must follow the subscription, even for duplicate titles or renames")
	}
}

func checkTimelineSections(t *testing.T) {
	t.Helper()
	location := time.FixedZone("Test", 3600)
	now := time.Date(2027, time.January, 1, 0, 30, 0, 0, location)
	items := []article{
		{id: "first", name: "A report", published: now},
		{id: "today", name: "Match today", published: now.Add(-15 * time.Minute).UTC()},
		{id: "yesterday", name: "Match yesterday", published: now.AddDate(0, 0, -1)},
		{id: "earlier", name: "Match earlier", published: now.AddDate(0, 0, -2)},
		{id: "undated", name: "Undated", published: time.Unix(0, 0)},
	}
	s := newShell(items, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.day = now
	s.update(false)
	s.Resize(1050, 680)
	s.Show()
	qt.QCoreApplication_ProcessEvents()
	checkRows := func(want ...int) {
		t.Helper()
		if got := s.timelineSectionRows; !slices.Equal(got, want) {
			t.Fatalf("timeline date headings are on rows %v, want %v", got, want)
		}
		if s.list.Count() != len(items) {
			t.Fatalf("timeline contains %d rows for %d articles", s.list.Count(), len(items))
		}
		for i := range items {
			height := s.rowHeight()
			if slices.Contains(want, i) {
				height += s.timelineHeadingHeight()
			}
			if got := s.list.Item(i).SizeHint().Height(); got != height {
				t.Fatalf("timeline row %d has size hint %d, want %d", i, got, height)
			}
		}
	}
	checkRows(0, 2, 3)
	y := s.timelineArticleTop(s.list.Item(0))
	heading := qt.NewQPoint2(20, y-1)
	defer heading.Delete()
	body := qt.NewQPoint2(20, y)
	defer body.Delete()
	if !s.timelineHeadingAt(heading) || s.timelineHeadingAt(body) {
		t.Fatal("date heading hit area overlaps the article")
	}
	for _, tc := range []struct {
		published time.Time
		want      string
	}{
		{items[1].published, "Today"},
		{items[2].published, "Yesterday"},
		{items[3].published, "30 December 2026"},
		{now.AddDate(0, 0, 1), "Saturday, 2 January"},
	} {
		if got := timelineSectionLabel(tc.published, now); got != tc.want {
			t.Fatalf("section label for %s is %q, want %q", tc.published, got, tc.want)
		}
	}

	s.search.SetText("match")
	checkRows(1, 2, 3)
	if !s.list.Item(0).IsHidden() || s.list.CurrentRow() != 1 || s.current.id != "today" {
		t.Fatal("search did not preserve the mapping between visible rows and articles")
	}
	next := s.timeline
	next.OldestFirst = true
	s.applyTimeline(next)
	checkRows(1, 2, 3)
	if s.items[1].id != "earlier" || s.list.CurrentRow() != 3 || s.current.id != "today" {
		t.Fatal("changing the sort order did not preserve the selected article and date headings")
	}
}

func checkReadHeadline(t *testing.T) {
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.applyTimeline(store.Timeline{HideIcons: true})
	s.Resize(1200, 750)
	s.Show()
	qt.QCoreApplication_ProcessEvents()
	s.items[1].name = "MMMM"
	rect := s.list.VisualItemRect(s.list.Item(1))
	if rect.IsEmpty() || s.list.Item(1).IsSelected() {
		t.Fatal("expected an unselected timeline row")
	}
	// Compare the strongest ink in the headline, excluding the unread dot
	// and the source line. A weight change alone should not pass this test.
	titleFont := rowHeadline(s.list.Font())
	defer titleFont.Delete()
	metrics := qt.NewQFontMetrics(titleFont)
	defer metrics.Delete()
	line := metrics.Height()
	titleTop := s.timelineArticleTop(s.list.Item(1)) - rect.Top() + s.rowPadding() + line
	for _, levels := range [][2]int{{0, 255}, {240, 32}} {
		fg, bg := levels[0], levels[1]
		palette := qt.NewQPalette()
		defer palette.Delete()
		base, text := qt.NewQColor3(bg, bg, bg), qt.NewQColor3(fg, fg, fg)
		defer base.Delete()
		defer text.Delete()
		palette.SetColor2(qt.QPalette__Base, base)
		palette.SetColor2(qt.QPalette__Text, text)
		s.list.SetPalette(palette)
		qt.QCoreApplication_ProcessEvents()
		ink := func(read bool) int {
			s.items[1].read = read
			pixmap := s.list.Viewport().GrabWithRectangle(rect)
			scale := pixmap.DevicePixelRatio()
			img := pixmap.ToImage()
			peak := 0
			for y := int(float64(titleTop) * scale); y < min(img.Height(), int(float64(titleTop+line)*scale)); y++ {
				for x := img.Height() / 2; x < img.Width(); x++ {
					v := int(img.Pixel(x, y) & 255)
					peak = max(peak, bg-v, v-bg)
				}
			}
			return peak
		}
		if read, unread := ink(true), ink(false); read == 0 || read >= unread {
			t.Fatalf("read headline should be visible but fainter on %d: read=%d unread=%d", bg, read, unread)
		}
	}
}
