package main

import (
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"
)

func checkArticleReadingCustomization(t *testing.T) {
	t.Helper()
	const target = "https://example.org/article"
	var opened string
	s := newShell([]article{
		{id: "first", name: "First article", author: "Example Writer", feed: "Paper",
			html: `<p>First paragraph.</p><p dir="rtl">RTL paragraph.</p><p><a href="` + target + `">Source link</a></p>`},
		{id: "cached", name: "Cached article", html: "<p>Feed copy.</p>", readerHTML: "<p>Saved copy.</p>"},
		{id: "uncached", name: "Uncached article", html: "<p>Feed copy only.</p>"},
	}, func(url *qt.QUrl) bool {
		opened = url.ToString()
		return true
	})
	defer s.Delete()
	s.Show()
	a := s.appearance
	a.TextAlignment, a.HideArticleDetails = "justify", true
	a.DefaultReaderView, a.LinkAction = savedReaderView, copyReaderLink
	s.applyAppearance(a)
	text := s.view.ToPlainText()
	if !strings.Contains(text, "Paper") || !strings.Contains(text, "First article") || strings.Contains(text, "Example Writer") {
		t.Fatalf("hiding article details changed the source or title, or left the author visible: %q", text)
	}
	for _, line := range []string{"First paragraph.", "RTL paragraph."} {
		cursor := s.view.Document().Find(line)
		defer releaseCursor(cursor)
		if cursor.IsNull() || cursor.BlockFormat().Alignment()&qt.AlignJustify == 0 {
			t.Errorf("body block %q did not adopt justified alignment", line)
		}
	}
	title := s.view.Document().Find("First article")
	defer releaseCursor(title)
	if title.BlockFormat().Alignment()&qt.AlignJustify != 0 {
		t.Fatal("body alignment leaked into the article title")
	}

	link := qt.NewQUrl3(target)
	defer link.Delete()
	s.view.AnchorClicked(link)
	if got := qt.QGuiApplication_Clipboard().Text(); got != target || opened != "" {
		t.Fatalf("copy-link preference copied %q and opened %q", got, opened)
	}

	s.previewRow(1)
	if !s.full.page.on || !strings.Contains(s.view.ToPlainText(), "Saved copy.") {
		t.Fatal("preferred Reader View did not use the saved article")
	}
	s.previewRow(2)
	if s.full.page.on || !strings.Contains(s.view.ToPlainText(), "Feed copy only.") {
		t.Fatal("uncached article did not fall back to the feed copy")
	}

	s.applyAppearance(defaultAppearance())
	s.previewRow(0)
	s.view.AnchorClicked(link)
	if opened != target || !strings.Contains(s.view.ToPlainText(), "Example Writer") {
		t.Fatal("restoring defaults did not restore browser links or the article details")
	}
	s.Close()
}
