package publicweb

import (
	"bytes"
	"context"
	"encoding/xml"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// Feed describes a feed in the document or one of its advertised links.
type Feed struct {
	Title, URL string
}

var feedDocument = resource{MaxHTMLBytes, []string{
	"text/html", "application/xhtml+xml", "application/rss+xml", "application/atom+xml",
	"application/rdf+xml", "application/xml", "text/xml",
}}

// FindFeeds reads one public HTTPS document. Advertised feeds are returned
// as choices without contacting their hosts.
func FindFeeds(ctx context.Context, address string) ([]Feed, error) {
	return findFeeds(ctx, address, direct)
}

func findFeeds(ctx context.Context, address string, transport http.RoundTripper) ([]Feed, error) {
	data, err := feedDocument.fetch(ctx, address, transport)
	if err != nil {
		return nil, err
	}
	base, _ := url.Parse(address)
	base.Fragment, base.RawFragment = "", ""
	if title, ok := feedTitle(data); ok {
		return []Feed{{title, base.String()}}, nil
	}
	return advertisedFeeds(data, base)
}

func feedTitle(data []byte) (string, bool) {
	var feed struct {
		XMLName xml.Name
		Channel struct {
			Title string `xml:"title"`
		} `xml:"channel"`
		Title string `xml:"title"`
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = charset.NewReaderLabel
	if err := decoder.Decode(&feed); err != nil {
		return "", false
	}
	switch feed.XMLName.Local {
	case "rss":
		return strings.TrimSpace(feed.Channel.Title), true
	case "RDF":
		if feed.XMLName.Space == "http://www.w3.org/1999/02/22-rdf-syntax-ns#" && feed.Channel.Title != "" {
			return strings.TrimSpace(feed.Channel.Title), true
		}
	case "feed":
		if feed.XMLName.Space == "http://www.w3.org/2005/Atom" {
			return strings.TrimSpace(feed.Title), true
		}
	}
	return "", false
}

func advertisedFeeds(data []byte, base *url.URL) ([]Feed, error) {
	input, err := charset.NewReader(bytes.NewReader(data), "")
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(input)
	if err != nil {
		return nil, err
	}
	for node := range doc.Descendants() {
		if node.Type == html.ElementNode && node.Data == "head" && node.Namespace == "" {
			return feedLinks(node, base), nil
		}
	}
	return nil, nil
}

func feedLinks(head *html.Node, base *url.URL) []Feed {
	const limit = 20
	pageURL := base.String()
	for node := range head.ChildNodes() {
		if node.Type == html.ElementNode && node.Data == "base" {
			if candidate, err := base.Parse(feedAttribute(node, "href")); err == nil {
				base = candidate
			}
			break
		}
	}
	var feeds []Feed
	seen := make(map[string]bool)
	for node := range head.ChildNodes() {
		if node.Type != html.ElementNode || node.Data != "link" {
			continue
		}
		rel := " " + strings.Join(strings.Fields(strings.ToLower(feedAttribute(node, "rel"))), " ") + " "
		kind, _, _ := mime.ParseMediaType(feedAttribute(node, "type"))
		href := feedAttribute(node, "href")
		if !strings.Contains(rel, " alternate ") || href == "" ||
			(kind != "application/rss+xml" && kind != "application/atom+xml" && kind != "application/rdf+xml") {
			continue
		}
		resolved, err := base.Parse(href)
		if err != nil {
			continue
		}
		resolved.Fragment, resolved.RawFragment = "", ""
		address := resolved.String()
		if address == pageURL || seen[address] || !AllowedURL(address) {
			continue
		}
		seen[address] = true
		feeds = append(feeds, Feed{feedAttribute(node, "title"), address})
		if len(feeds) == limit {
			break
		}
	}
	return feeds
}

func feedAttribute(node *html.Node, name string) string {
	for _, a := range node.Attr {
		if a.Namespace == "" && a.Key == name {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}
