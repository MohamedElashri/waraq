package reader

import (
	"strings"
	"testing"

	"waraq/internal/publicweb"
)

func TestExtract(t *testing.T) {
	const original = "https://example.org/news/story"
	const paragraph = "At dawn we crossed the glacier in pairs, roped together for the long ascent. By noon the clouds had cleared and we could see the village far below."
	page := `<html><head><title>Winter walks</title></head><body>
      <nav>Subscription offers</nav><main><article><h1>Winter walks</h1>
      <script>badcode()</script><style>body{display:none}</style>` +
		strings.Repeat("<p>"+paragraph+"</p>", 4) +
		`<p onclick="badcode()"><a href="map">Trail map</a> <a href="javascript:badcode()">More</a></p>
      <img src="/hill.jpg" onerror="badcode()" alt="Hillside">
      </article></main><footer>Cookie settings</footer></body></html>`
	c, err := Extract([]byte(page), original)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.Text, paragraph) || !strings.Contains(c.HTML, `href="https://example.org/news/map"`) || !strings.Contains(c.HTML, `src="https://example.org/hill.jpg"`) {
		t.Fatalf("missing article or relative resources: %s", c.HTML)
	}
	for _, bad := range []string{"Subscription offers", "Cookie settings", "badcode", "onclick", "onerror", "display:none", "<script"} {
		if strings.Contains(c.HTML, bad) || strings.Contains(c.Text, bad) {
			t.Errorf("retained %q", bad)
		}
	}
	body, err := ArticleHTML(c.HTML, "Journal", "Winter walks", "")
	if err != nil || strings.Contains(body, "hill.jpg") || !strings.Contains(body, "[Hillside]") || strings.Count(body, "Winter walks") != 1 {
		t.Fatalf("unsafe or duplicate content: %v %s", err, body)
	}
}

func TestExtractRejectsUnusablePages(t *testing.T) {
	for _, page := range []string{"", "<p>Sign in</p>", strings.Repeat("<p>hi</p>", 20001), strings.Repeat("x", publicweb.MaxHTMLBytes+1)} {
		if c, err := Extract([]byte(page), "https://example.org/page"); err == nil || c != (Content{}) {
			t.Fatalf("accepted unusable page (%d bytes)", len(page))
		}
	}
}

func TestExtractRecommendations(t *testing.T) {
	const heading = "<h2>Related Articles</h2>"
	const card = `<div><p><img src="/extra.jpg"></p><h3>Suggested story</h3><p>More news from the mountain.</p><p><a href="/news">Read Article</a></p></div>`
	const story = "Today we walked along the mountain trail, stopped for lunch and headed back into the village, weary from a very long trek along the ridge."
	page := "<article><p>" + story + "</p>" + heading + "<p>References to keep. " + story + "</p>" +
		"<div>" + heading + "<div>" + card + card + "</div></div>" +
		"<p>Afterword. " + story + "</p></article>"
	c, err := Extract([]byte(page), "https://example.org/post")
	if err != nil || strings.Contains(c.HTML, "extra.jpg") || strings.Contains(c.Text, "Suggested story") ||
		strings.Count(c.Text, "Related Articles") != 1 || !strings.Contains(c.Text, "References to keep.") || !strings.Contains(c.Text, "Afterword.") {
		t.Fatalf("recommendation cleanup: %v, %s", err, c.HTML)
	}
}

func TestExtractEncoding(t *testing.T) {
	for _, tc := range []struct{ source, word string }{
		{"\u0648\u0631\u0642", "\u0648\u0631\u0642"},
		{"caf\xe9", "caf\u00e9"},
	} {
		page := "<article><p>" + strings.Repeat(tc.source+" ", 140) + "</p></article>"
		c, err := Extract([]byte(page), "https://example.org/news")
		if err != nil || !strings.Contains(c.Text, tc.word) {
			t.Fatalf("unreadable text for %q: %v", tc.word, err)
		}
	}
}
