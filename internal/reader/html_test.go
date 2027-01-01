package reader

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

// HTML rebuilds the article with a small set of tags. Never pass feed styles,
// resource URLs or raw attributes to QTextBrowser.
func HTML(src string) (string, error) {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", err
	}
	var out strings.Builder
	markup{}.writeNode(&out, doc, "")
	return out.String(), nil
}

// ArticleHTML supplies the reader header. Reuse a leading masthead and
// matching title so their links survive without repeating the headings.
func ArticleHTML(src, feed, title, date string) (string, error) {
	return RenderArticle(src, Header{Feed: feed, Title: title, Date: date}, nil)
}

func TestArticleHTML(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"broken markup", "<p>before <b>after", "<p>before <b>after</b></p>"},
		{"direction", `<p dir="rtl" style="background:url(file:///x)">text</p>`, `<p dir="rtl">text</p>`},
		{"images", `<img width=4000 src="https://example.org/a" alt="&lt;img&gt;"><img src="file:///x">`, "<i>[&lt;img&gt;]</i><i>[Image unavailable]</i>"},
		{"resources", `<link href="file:///x"><p background="file:///x">text</p><script>hidden</script><style>body{}</style><iframe src="file:///x">hidden</iframe>`, "<p>text</p>"},
		{"link", `<a href="https://example.org/?a=1&amp;b=2" onclick="bad()">read</a>`, `<a href="https://example.org/?a=1&amp;b=2">read</a>`},
		{"code", "<pre><code>&lt;b&gt;&amp;</code></pre>", "<pre><code>&lt;b&gt;&amp;</code></pre>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := HTML(tc.input)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestRepeatedByline(t *testing.T) {
	published := time.Date(2026, 11, 4, 12, 0, 0, 0, time.Local)
	h := Header{Feed: "Paper", Title: "Story", Author: "Jo Chen; Mira Bell", Date: published.Format("2 Jan 2006, 15:04")}
	const author = "Jo Chen, Mira Bell"
	const body = "News from the coast."
	const src = "<div><div><h1>Paper</h1><h1>Story</h1>\n" +
		"<p class=author>Jo Chen,  Mira Bell<br>\n4 November 2026</p><p>" + body + "</p></div></div>"
	rendered, err := RenderArticle(src, h, nil)
	if err != nil || Text(rendered) != "Paper Story By Jo Chen; Mira Bell, 4 Nov 2026, 12:00 "+body {
		t.Fatalf("unexpected byline in %q, %v", rendered, err)
	}
	if text := Text(src); !strings.Contains(text, author) || Preview(text, h.Feed, h.Title, h.Author, published) != body {
		t.Fatalf("search and preview should differ for %q", text)
	}
	for _, line := range []string{
		author + " walked into town.",
		author + " 4 November 2025",
		"Another writer 4 November 2026",
		"By " + author + " 4 November 2026 in Paris",
		`<a href="https://example.org/">` + author + "</a> 4 November 2026",
		author + ` 4 November 2026<img src="x" alt="Photo">`,
	} {
		src := "<p>" + line + "</p><p>" + body + "</p>"
		rendered, err := RenderArticle(src, h, nil)
		want, _ := HTML(src)
		if err != nil || !strings.HasSuffix(rendered, want) {
			t.Errorf("lost credit or prose %q in %s, %v", line, rendered, err)
		}
	}
}

func TestLinkPolicy(t *testing.T) {
	for _, href := range []string{"file:///x", "qrc:/icon", "data:text/html,test", "javascript:void(0)", "//host", "../file", "http:/x", "https://user@example.org", "fi&#108;e:///x"} {
		got, err := HTML(`<a href="` + href + `">text</a>`)
		if err != nil || got != "text" {
			t.Errorf("unsafe link %q produced %q, %v", href, got, err)
		}
	}
	for _, href := range []string{"http://example.org", "https://example.org/path#top"} {
		got, err := HTML(`<a href="` + href + `">text</a>`)
		if err != nil || !strings.Contains(got, href) {
			t.Errorf("missing link %q in %q, %v", href, got, err)
		}
	}
}

func TestArticleHeader(t *testing.T) {
	const link = `<a href="https://example.org/">Feed</a>`
	const source = `<div class="article-header"><p class="publisher">Feed</p>`
	const date = `<p class="published">Today</p>`
	const headline = "<h1>Title</h1>" + date + "</div>"
	for _, tc := range []struct{ src, want string }{
		{"<div> <h1>" + link + "</h1>  <h1>Title</h1><p>Content</p></div>", `<div class="article-header"><p class="publisher">` + link + "</p>" + headline + "<div>   <p>Content</p></div>"},
		{"<h1>Title</h1><p>content</p>", source + headline + "<p>content</p>"},
		{"<p>First</p><h1>Title</h1>", source + headline + "<p>First</p><h1>Title</h1>"},
		{`<h1><a href="file:///tmp/x">Feed</a></h1><h1>Title</h1>`, source + headline},
		{`<h1 dir="rtl"><a href="https://example.org/">Title</a></h1>`, source + `<h1 dir="rtl"><a href="https://example.org/">Title</a></h1>` + date + `</div>`},
		{"", source + headline},
	} {
		got, err := ArticleHTML(tc.src, "Feed", "Title", "Today")
		if err != nil || got != tc.want {
			t.Errorf("got %q, %v, want %q", got, err, tc.want)
		}
	}
}

func TestMissingArticleMetadata(t *testing.T) {
	const heading = "<h1>Only title</h1>"
	const header, dateAndBody = `<div class="article-header">`, `<p class="published">Today</p></div><p>Body</p>`
	for _, tc := range []struct{ src, want string }{
		{heading + "<p>Body</p>", header + heading + dateAndBody},
		{"<p>Body</p>", header + dateAndBody},
	} {
		got, err := ArticleHTML(tc.src, "", "", "Today")
		if err != nil || got != tc.want {
			t.Errorf("got %q, %v, want %q", got, err, tc.want)
		}
	}
}

func TestArticleBylineAndIcon(t *testing.T) {
	header := Header{Feed: "Paper", Author: " <b>One & Two</b> ", Title: "Title", Date: "Monday", IconSize: 36}
	const input = `<h1><a href="https://example.org/">Paper</a></h1><h1>Title</h1><p>Text</p>`
	got, err := RenderArticle(input, header, nil)
	const want = `<div class="article-header"><p class="publisher"><img src="waraq-feed:icon" width="36" height="36" align="right" alt=""><a href="https://example.org/">Paper</a></p><h1>Title</h1><p class="published">By &lt;b&gt;One &amp; Two&lt;/b&gt;, Monday</p></div><p>Text</p>`
	if err != nil || got != want {
		t.Fatalf("unexpected article header %q, %v", got, err)
	}
	header = Header{Author: " Writer "}
	got, err = RenderArticle("", header, nil)
	if err != nil || got != `<div class="article-header"><p class="published">By Writer</p></div>` {
		t.Fatalf("unexpected author without feed %q, %v", got, err)
	}
	header.Feed = "WRITER"
	got, err = RenderArticle("", header, nil)
	if err != nil || got != `<div class="article-header"><p class="publisher">WRITER</p></div>` {
		t.Fatalf("duplicate author %q, %v", got, err)
	}
}

func TestArticleHeaderLinks(t *testing.T) {
	const title = "Winter & Spring"
	const original = "https://articles.example:8443/winter?part=1&lang=en#top"
	const titleLink = `<h1><a href="https://articles.example:8443/winter?part=1&amp;lang=en#top">Winter &amp; Spring</a></h1>`
	const publisher = `<div class="article-header"><p class="publisher">`
	for _, tc := range []struct {
		name, body, website, article, want string
	}{
		{
			name:    "use canonical links for existing headings",
			body:    `<h1><a href="https://other.example/"><em>Paper</em></a></h1><h1 dir="ltr"><a href="https://other.example/story">Winter &amp; Spring</a></h1><p>Body</p>`,
			website: "https://paper.example/news?edition=2&lang=en",
			article: original,
			want: publisher + `<a href="https://paper.example/news?edition=2&amp;lang=en"><em>Paper</em></a></p>` +
				`<h1 dir="ltr"><a href="https://articles.example:8443/winter?part=1&amp;lang=en#top">Winter &amp; Spring</a></h1></div><p>Body</p>`,
		},
		{
			name:    "use the article origin when the cached feed has no website",
			article: original,
			want:    publisher + `<a href="https://articles.example:8443">Paper</a></p>` + titleLink + `</div>`,
		},
		{
			name:    "link the website even if the article URL is unavailable",
			website: "http://paper.example/edition",
			article: "file:///tmp/article",
			want:    publisher + `<a href="http://paper.example/edition">Paper</a></p><h1>Winter &amp; Spring</h1></div>`,
		},
		{
			name:    "keep both labels plain for invalid URLs",
			website: "javascript:alert(1)",
			article: "https://user@articles.example/winter",
			want:    publisher + `Paper</p><h1>Winter &amp; Spring</h1></div>`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RenderArticle(tc.body, Header{Feed: "Paper", Title: title, WebsiteURL: tc.website, ArticleURL: tc.article}, nil)
			if err != nil || got != tc.want {
				t.Fatalf("article header = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestLocalImages(t *testing.T) {
	const input = `<a href="https://example.org/">Before<img src="photo.png" onload="bad()" alt="&lt;title&gt;">After</a><a href="waraq-image:0">Fake</a><img src="missing" alt="Blocked">`
	got, err := RenderArticle(input, Header{}, func(src string) (int, int, int) {
		if src == "photo.png" {
			return 0, 256, 128
		}
		return 0, 0, 0
	})
	const want = `<a href="https://example.org/">Before</a><a href="waraq-image:0"><img src="waraq-image:0" width="256" height="128" alt="&lt;title&gt;"></a><a href="https://example.org/">After</a>Fake<i>[Blocked]</i>`
	if err != nil || got != want {
		t.Fatalf("unexpected sanitized image: %q, %v", got, err)
	}
}
