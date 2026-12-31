package main

import (
	"image"
	"image/color"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/reader"
)

func checkArticleHeader(t *testing.T) {
	t.Helper()
	checkLateHeaderIcon(t, "Mira")
	checkLateHeaderIcon(t, "")
	checkPublisherIcon(t)
	view := newReader(nil, func(*qt.QUrl) bool { return false })
	defer view.Delete()
	view.Resize(320, 480)
	view.Show()
	a := article{feed: "Paper", author: "Mira <Bell>", name: "Winter trail", html: "<p>Body</p>"}
	for _, theme := range themes {
		appearance := defaultAppearance()
		appearance.Theme = theme
		setTypography(view, appearance)
		showArticle(view, &a)
		doc := view.Document()
		feed := doc.Find(a.feed)
		defer releaseCursor(feed)
		byline := doc.Find("By " + a.author)
		defer releaseCursor(byline)
		title := doc.Find(a.name)
		defer releaseCursor(title)
		date := doc.Find(a.published.Local().Format("2 Jan 2006, 15:04"))
		defer releaseCursor(date)
		if byline.IsNull() || title.IsNull() || date.IsNull() || byline.Position() <= feed.Position() ||
			byline.Position() >= title.Position() || title.Position() >= date.Position() {
			t.Fatalf("unexpected %s header order %q", theme, view.ToPlainText())
		}
		p := view.Palette()
		secondary := secondaryText(p.ColorWithCr(qt.QPalette__Text), p.ColorWithCr(qt.QPalette__Base))
		want := secondary.Name()
		secondary.Delete()
		if date.CharFormat().Foreground().Color().Name() != want || byline.CharFormat().Foreground().Color().Name() != want {
			t.Fatalf("header does not use %s article colors", theme)
		}
		divider := doc.Begin().Next().BlockFormat().Background().Color()
		if divider.Name() != want || divider.Alpha() == 0 || divider.Alpha() >= 128 {
			t.Fatalf("expected a quiet divider in %s", theme)
		}
	}
	for _, size := range []int{10, 13, 22} {
		appearance := defaultAppearance()
		appearance.FontSize = size
		setTypography(view, appearance)
		showArticle(view, &a)
		doc := view.Document()
		font := func(text string) *qt.QFont {
			cursor := doc.Find(text)
			defer releaseCursor(cursor)
			return cursor.CharFormat().Font()
		}
		title := font(a.name)
		date := font(a.published.Local().Format("2 Jan 2006, 15:04"))
		body := font("Body")
		if title.PointSize() <= body.PointSize() || body.PointSize() != size || date.PointSize() >= size ||
			date.Weight() != qt.QFont__Medium {
			t.Fatalf("lost header hierarchy at %d pt: title %d, body %d, date %d (%d)", size,
				title.PointSize(), body.PointSize(), date.PointSize(), date.Weight())
		}
	}
}

func checkPublisherIcon(t *testing.T) {
	t.Helper()
	pic := image.NewRGBA(image.Rect(0, 0, 16, 8))
	pic.SetRGBA(0, 0, color.RGBA{R: 253, A: 255})
	icon := publisherIcon(pic, 48)
	// Inspect frame pixels at native resolution even on a scaled desktop.
	smallSize, largeSize := qt.NewQSize2(16, 16), qt.NewQSize2(48, 48)
	defer smallSize.Delete()
	defer largeSize.Delete()
	small := icon.Pixmap3(smallSize, 1).ToImage()
	if small.PixelColor(0, 0).Alpha() != 0 || small.PixelColor(0, 4).Red() != 253 {
		t.Fatal("publisher logo was stretched or lost its native small frame")
	}
	if large := icon.Pixmap3(largeSize, 1); large.Width() != 48 || large.Height() != 48 {
		t.Fatal("missing full-size timeline icon")
	}
}

func checkLateHeaderIcon(t *testing.T, author string) {
	t.Helper()
	// Long documents expose Qt's temporary scroll range during layout.
	body := strings.Repeat("<p>Some more text that must wrap across several lines to make the maximum scroll range depend on layout.</p>", 240)
	s := newShell([]article{{id: "story", feed: "Paper", feedID: "Paper", author: author, name: "Long story", html: body}}, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	qt.QCoreApplication_ProcessEvents()
	if s.view.HorizontalScrollBar().Maximum() != 0 {
		t.Fatal("the initial article did not wrap to the centered viewport")
	}
	bar := s.view.VerticalScrollBar()
	middle := s.articleRange() / 2
	cursor := s.view.Document().Find("must wrap")
	defer releaseCursor(cursor)
	// Select backwards. The icon adds a character before both endpoints.
	start, end := cursor.SelectionStart(), cursor.SelectionEnd()
	cursor.SetPosition(end)
	cursor.SetPosition2(start, qt.QTextCursor__KeepAnchor)
	s.view.SetTextCursor(cursor)
	bar.SetValue(middle)
	for _, visible := range []bool{true, false} {
		if visible {
			// Use a local test icon in the same redraw path as a late load.
			s.loadedFeedIcons["Paper"] = true
			s.redrawImages()
		} else {
			s.resetFeedIcons()
		}
		qt.QCoreApplication_ProcessEvents()
		checkHeaderIcon(t, s, visible)
		if visible {
			doc := s.view.Document()
			divider := doc.DocumentLayout().BlockBoundingRect(doc.Begin().Next())
			if divider.Top()-doc.DocumentMargin() < float64(2*sourceHeight(s.view, s.appearance.FontSize)) {
				t.Fatal("publisher icon overlaps the divider")
			}
		}
		if bar.Value() != middle || s.current.read {
			t.Errorf("header icon changed the preview: offset %d, want %d, read %v", bar.Value(), middle, s.current.read)
		}
		got := s.view.TextCursor()
		defer releaseCursor(got)
		if got.SelectedText() != "must wrap" || got.Position() >= got.Anchor() {
			t.Errorf("header icon lost the original backwards text selection")
		}
	}
	s.Close()
}

func checkHeaderIcon(t *testing.T, s *shell, visible bool) {
	t.Helper()
	name := qt.NewQUrl3(reader.HeaderIcon)
	defer name.Delete()
	if s.view.Document().Resource(int(qt.QTextDocument__ImageResource), name).IsValid() != visible ||
		strings.Contains(s.view.ToHtml(), reader.HeaderIcon) != visible || len(s.pictures.page.urls) != 0 {
		t.Fatalf("unexpected header icon, want visible=%v and no article image requests", visible)
	}
}
