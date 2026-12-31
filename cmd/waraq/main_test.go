package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"
)

func TestReader(t *testing.T) {
	t.Setenv("QT_QPA_PLATFORM", "offscreen")
	app := qt.NewQApplication([]string{"waraq-test"})
	defer app.Delete()
	configureDesktop()
	if qt.QGuiApplication_DesktopFileName() != "waraq" || qt.QGuiApplication_ApplicationDisplayName() != "Waraq" || qt.QGuiApplication_WindowIcon().IsNull() {
		t.Fatal("missing desktop identity or icon")
	}
	checkAccessibility(t)
	checkUpdates(t)
	checkDesktopFontChange(t)
	checkSidebar(t)
	checkTimelineRows(t)

	checkArticles(t)
	checkArticleHeader(t)
	checkAppearance(t)
	checkToolbarDialog(t)
	checkWorkspace(t)
	checkReadingControls(t)
	checkPreview(t)
	checkFeedNavigation(t)
	checkSearchOptions(t)
	checkShare(t)
	checkReadingContinuity(t)
	checkImages(t)
	checkReaderView(t)
	checkArticleFind(t)
	checkReadingHistory(t)
	checkShell(t)
	checkTimeline(t)
	checkTimelineOptions(t)
	checkSelection(t)
	checkBatchSync(t)
	checkFeedIcons(t)
	checkMenus(t)
	checkConnection(t)
	checkHistoryDownload(t)
	checkReconnectFlags(t)
	checkAutomaticReconnect(t)
	checkOffline(t)
	checkSync(t)
}

func checkArticles(t *testing.T) {
	var opened []string
	view := newReader(nil, func(link *qt.QUrl) bool {
		opened = append(opened, link.ToString())
		return true
	})
	defer view.Delete()
	view.Resize(320, 480)
	view.Show()

	story := article{feed: "Source", name: "Headline", html: "<h1>Headline</h1><p>Body</p>"}
	showArticle(view, &story)
	doc := view.Document()
	source := doc.Find(story.feed)
	defer releaseCursor(source)
	title := doc.Find(story.name)
	defer releaseCursor(title)
	date := doc.Find(story.published.Local().Format("2 Jan 2006, 15:04"))
	defer releaseCursor(date)
	body := doc.Find("Body")
	defer releaseCursor(body)
	if source.IsNull() || title.IsNull() || date.IsNull() || body.IsNull() ||
		source.Position() >= title.Position() || title.Position() >= date.Position() || date.Position() >= body.Position() ||
		strings.Count(view.ToPlainText(), story.name) != 1 {
		t.Fatal("expected source, one headline, publication date, then article text")
	}
	if title.CharFormat().FontPointSize() <= body.CharFormat().FontPointSize() ||
		date.CharFormat().FontPointSize() >= body.CharFormat().FontPointSize() {
		t.Fatal("expected a prominent headline and a smaller publication date")
	}

	expected := [][]string{
		{"Ferry wake", "14 cm", "Last entry at sunset."},
		{"ReadingList(ctx, 100, continuation)", "API guide", "local file"},
		{"على ضفاف البحيرة", "Waraq", "paper or leaves"},
		{"Image unavailable", "18:30", "a warm jacket and"},
	}
	for i, sample := range samples {
		showArticle(view, &sample)
		qt.QCoreApplication_ProcessEvents()
		for _, want := range expected[i] {
			if !strings.Contains(view.ToPlainText(), want) {
				t.Errorf("%s missing %q", sample.name, want)
			}
		}
		if overflow := view.HorizontalScrollBar().Maximum(); overflow > 0 {
			t.Errorf("%s overflows by %d px", sample.name, overflow)
		}
		if i == 0 && view.VerticalScrollBar().Maximum() == 0 {
			t.Error("long article should scroll")
		}
	}
	if view.OpenLinks() || view.OpenExternalLinks() || len(opened) > 0 || !view.Source().IsEmpty() {
		t.Fatal("automatic navigation enabled or triggered")
	}
	path := filepath.Join(t.TempDir(), "local.html")
	if err := os.WriteFile(path, []byte("<p>Local content</p>"), 0600); err != nil {
		t.Fatal(err)
	}
	if view.LoadResource(int(qt.QTextDocument__HtmlResource), qt.QUrl_FromLocalFile(path)).IsValid() {
		t.Error("resource loader accepted an existing local file")
	}
	for _, raw := range []string{"file:///example.invalid", "qrc:/icon", "https://example.org/post"} {
		link := qt.NewQUrl3(raw)
		if view.LoadResource(int(qt.QTextDocument__ImageResource), link).IsValid() {
			t.Errorf("resource loader accepted %s", raw)
		}
		view.AnchorClicked(link)
		link.Delete()
	}
	if !slices.Equal(opened, []string{"https://example.org/post"}) {
		t.Errorf("unexpected link actions %v", opened)
	}
}
