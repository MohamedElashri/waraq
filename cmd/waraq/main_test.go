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
	checkArticleCursor(t)
	checkScrollbarDrag(t)
	checkArticleHeader(t)
	checkArticleMedia(t)
	checkReaderWordSelection(t)
	checkArticleExport(t)
	checkArticlePDF(t)
	checkAppearance(t)
	checkSettings(t)
	checkShortcutPreferences(t)
	checkArticleReadingCustomization(t)
	checkToolbarDialog(t)
	checkWorkspace(t)
	checkCompactWorkspace(t)
	checkCompactToolbarWidth(t)
	checkTimelineEmptyActions(t)
	checkReadingControls(t)
	checkPreview(t)
	checkFeedNavigation(t)
	checkSearchOptions(t)
	checkShare(t)
	checkReadingContinuity(t)
	checkImages(t)
	checkImageGallery(t)
	checkReaderView(t)
	checkArticleFind(t)
	checkMixedArticle(t)
	checkIndexedSearch(t)
	checkSavedSearch(t)
	checkLongArabicArticle(t)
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
	checkSubscriptionActions(t)
	checkFeedDetails(t)
	checkRequestedSubscription(t)
	checkCacheStorage(t)
	checkFeedMove(t)
	checkAutomaticReader(t)
	checkArticleLabels(t)
	checkOPMLWorkflow(t)
	checkAutomaticReconnect(t)
	checkActiveReconnect(t)
	checkWakeRefresh(t)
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

func checkArticleCursor(t *testing.T) {
	view := newReader(nil, func(*qt.QUrl) bool { return false })
	defer view.Delete()
	view.Resize(420, 400)
	view.Show()
	const link = "https://example.org/article"
	story := article{name: "Headline", html: `<p>Select this text.</p><p><a href="` + link + `">Read the source</a></p>`}
	showArticle(view, &story)
	qt.QCoreApplication_ProcessEvents()

	viewport := view.Viewport()
	textRect := func(text string) *qt.QRect {
		t.Helper()
		cursor := view.Document().Find(text)
		defer releaseCursor(cursor)
		if cursor.IsNull() {
			t.Fatalf("missing article text %q", text)
		}
		cursor.SetPosition(cursor.SelectionStart())
		return view.CursorRect(cursor)
	}
	mouse := func(kind qt.QEvent__Type, x, y int, button, buttons qt.MouseButton) {
		point := qt.NewQPointF3(float64(x), float64(y))
		defer point.Delete()
		event := qt.NewQMouseEvent(kind, point, button, buttons, qt.NoModifier)
		defer event.Delete()
		qt.QCoreApplication_SendEvent(viewport.QObject, event.QEvent)
	}
	hover := func(label string, x, y int, want qt.CursorShape) {
		t.Helper()
		mouse(qt.QEvent__MouseMove, x, y, qt.NoButton, qt.NoButton)
		if got := viewport.Cursor().Shape(); got != want {
			t.Errorf("%s cursor = %v, want %v", label, got, want)
		}
	}
	text := textRect("Select")
	source := textRect("Read the source")
	hover("body text", text.X()+2, text.Center().Y(), qt.IBeamCursor)
	wordGap := (textRect(" this").X() + textRect("this").X()) / 2
	hover("between words in the same line", wordGap, text.Center().Y(), qt.IBeamCursor)
	hover("space beside the line", viewport.Width()-10, text.Center().Y(), qt.ArrowCursor)
	hover("link", source.X()+2, source.Center().Y(), qt.PointingHandCursor)
	hover("blank below article", source.X()+2, viewport.Height()-10, qt.ArrowCursor)

	start, end, y := text.X(), textRect(" text.").X(), text.Center().Y()
	mouse(qt.QEvent__MouseButtonPress, start, y, qt.LeftButton, qt.LeftButton)
	mouse(qt.QEvent__MouseMove, end, y, qt.NoButton, qt.LeftButton)
	mouse(qt.QEvent__MouseButtonRelease, end, y, qt.LeftButton, qt.NoButton)
	cursor := view.TextCursor()
	defer releaseCursor(cursor)
	if got := cursor.SelectedText(); got != "Select this" {
		t.Errorf("drag selected %q, want %q", got, "Select this")
	}

	story.html = strings.Repeat("<p>x</p>", 35) + `<p>Bottom <a href="` + link + `">paragraph.</a></p>`
	showArticle(view, &story)
	bar := view.VerticalScrollBar()
	bar.SetValue(bar.Maximum())
	bottom := textRect("Bottom")
	hover("scrolled body text", bottom.X()+2, bottom.Center().Y(), qt.IBeamCursor)

	bottomLink := textRect("paragraph.")
	local := qt.NewQPoint2(bottomLink.X()+2, bottomLink.Center().Y())
	defer local.Delete()
	original := qt.QCursor_Pos()
	defer qt.QCursor_SetPosWithQPoint(original)
	qt.QCursor_SetPosWithQPoint(viewport.MapToGlobalWithQPoint(local))
	qt.QCoreApplication_ProcessEvents()
	if !viewport.UnderMouse() || viewport.Cursor().Shape() != qt.PointingHandCursor {
		t.Fatal("pointer must start over the scrolled link")
	}
	bar.SetValue(0)
	if got := viewport.Cursor().Shape(); got != qt.ArrowCursor {
		t.Errorf("scrolling the link away left cursor %v over whitespace", got)
	}
	bar.SetValue(bar.Maximum())
	if got := viewport.Cursor().Shape(); got != qt.PointingHandCursor {
		t.Errorf("scrolling the link back left cursor %v over the link", got)
	}
}

func checkLongArabicArticle(t *testing.T) {
	t.Helper()
	view := newReader(nil, func(*qt.QUrl) bool { return false })
	defer view.Delete()
	view.Resize(580, 600)
	view.Show()
	const sentence = "قَرَأْتُ النَّصَّ العَرَبِيَّ بِالتَّشْكِيلِ، ثُمَّ جَرَّبْتُ Waraq 2.4 (Linux). "
	paragraph := "<p>" + strings.Repeat(sentence, 5) + "</p>"
	const table = `<table dir="rtl"><tr><td>الأَوَّل</td><td>الثَّانِي</td></tr></table>`
	story := article{name: "دِرَاسَةٌ (2008-2025)", html: strings.Repeat(paragraph, 160) +
		"<p>الأَعْوَامُ 2010\u20132022</p>" + table + "<p>English appendix</p>"}
	showArticle(view, &story)
	qt.QCoreApplication_ProcessEvents()
	if strings.Count(view.ToPlainText(), sentence) != 800 || view.VerticalScrollBar().Maximum() == 0 {
		t.Fatal("long vocalized article lost text or did not scroll")
	}
	// Check visual order as well as logical text, including near the end.
	x := func(text string) int {
		t.Helper()
		cursor := view.Document().Find(text)
		defer releaseCursor(cursor)
		if cursor.IsNull() {
			t.Fatalf("missing %q", text)
		}
		view.SetTextCursor(cursor)
		view.EnsureCursorVisible()
		cursor.SetPosition(cursor.SelectionStart() + 1)
		return view.CursorRect(cursor).X()
	}
	for _, width := range []int{580, 365} {
		view.Resize(width, 600)
		qt.QCoreApplication_ProcessEvents()
		if x("2008") >= x("2025") || x("2010") >= x("2022") {
			t.Fatalf("reversed year range at width %d", width)
		}
		if x("الأَوَّل") <= x("الثَّانِي") {
			t.Fatalf("left-to-right table at width %d", width)
		}
		if view.HorizontalScrollBar().Maximum() != 0 || view.VerticalScrollBar().Value() == 0 {
			t.Fatalf("unexpected overflow or position at width %d", width)
		}
	}
}
