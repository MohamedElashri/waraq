package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func checkTimelineRows(t *testing.T) {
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
			img := s.list.Viewport().GrabWithRectangle(rect).ToImage()
			peak := 0
			for y := 0; y < img.Height()/2; y++ {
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
