package publicweb

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestFindFeeds(t *testing.T) {
	const address = "https://example.org/blog/index.html"
	for _, tc := range []struct {
		name, kind, body string
		want             []Feed
	}{
		{"advertised choices", "text/html; charset=utf-8", `<!doctype html><head>
			<base href="https://example.org/news/">
			<link rel="alternate" type="application/rss+xml" title="News &amp; notes" href="feeds/main.xml">
			<link rel="ALTERNATE" type="application/atom+xml" title="Announcements" href="//feeds.example.org/announce">
			<link rel="alternate" type="application/rss+xml" href="feeds/main.xml#duplicate">
			<link rel="alternate" type="application/rss+xml" href="http://feeds.example.org/insecure">
			<link rel="alternate" type="application/rss+xml" href="https://localhost/restricted">
			<link rel="alternate" type="application/rss+xml" href="https://user@example.org/restricted">
			<link rel="stylesheet" type="application/rss+xml" href="/unrelated">
			<link rel="alternate" type="text/html" href="/amp">
			</head><body><p>Story</p></body>`, []Feed{
			{"News & notes", "https://example.org/news/feeds/main.xml"}, {"Announcements", "https://feeds.example.org/announce"},
		}},
		{"RSS feed title", "application/rss+xml", `<rss version="2.0"><channel><title> RSS desk </title><item><title>Ignore article title</title></item></channel></rss>`, []Feed{{"RSS desk", address}}},
		{"Atom feed title", "application/atom+xml", `<feed xmlns="http://www.w3.org/2005/Atom"><title>Atom desk</title></feed>`, []Feed{{"Atom desk", address}}},
		{"page without feeds", "text/html", `<html><head><title>Page</title></head><body><a href="feed.xml">Feed</a></body></html>`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			transport := fixture(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.String() != address || req.Method != http.MethodGet || len(req.Header) != 1 ||
					!strings.Contains(req.Header.Get("Accept"), "application/rss+xml") {
					t.Fatal("discovery should request the supplied URL anonymously")
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {tc.kind}},
					Body: io.NopCloser(strings.NewReader(tc.body)), ContentLength: int64(len(tc.body))}, nil
			})
			got, err := findFeeds(t.Context(), address, transport)
			if err != nil || calls != 1 || !slices.Equal(got, tc.want) {
				t.Fatalf("got feeds %+v, %d requests, error %v, want %+v", got, calls, err, tc.want)
			}
		})
	}
}
