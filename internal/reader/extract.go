package reader

import (
	"bytes"
	"errors"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"

	readability "codeberg.org/readeck/go-readability/v2"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	"waraq/internal/publicweb"
)

type Content struct {
	HTML, Text string
}

// Extract only parses the downloaded document. Readability resolves relative
// links against the original URL. Qt receives a separate, local-only rendering.
func Extract(data []byte, original string) (Content, error) {
	unavailable := errors.New("no readable article")
	if len(data) == 0 || len(data) > publicweb.MaxHTMLBytes || !publicweb.AllowedURL(original) {
		return Content{}, unavailable
	}
	base, err := url.Parse(original)
	if err != nil {
		return Content{}, unavailable
	}
	var input io.Reader = bytes.NewReader(data)
	if !utf8.Valid(data) {
		input, err = charset.NewReader(input, "")
		if err != nil {
			return Content{}, unavailable
		}
	}
	// Parse once as UTF-8 so Readability does not guess the encoding again.
	doc, err := html.Parse(input)
	if err != nil {
		return Content{}, unavailable
	}
	parser := readability.NewParser()
	parser.MaxElemsToParse = 20000
	parser.DisableJSONLD = true
	article, err := parser.ParseAndMutate(doc, base)
	if err != nil || article.Node == nil {
		return Content{}, unavailable
	}
	var out strings.Builder
	markup{cache: true}.writeNode(&out, article.Node, "")
	if out.Len() > publicweb.MaxHTMLBytes {
		return Content{}, unavailable
	}
	text := Text(out.String())
	// Reject empty pages and short interstitials instead of caching them.
	if utf8.RuneCountInString(text) < 120 {
		return Content{}, unavailable
	}
	return Content{HTML: out.String(), Text: text}, nil
}

// Only skip a dedicated recommendation block: a heading followed by a
// single list of linked cards. A heading within the story is not a cutoff.
func recommendations(n *html.Node) bool {
	if n.Data != "div" && n.Data != "section" && n.Data != "aside" {
		return false
	}
	heading := nextContent(n.FirstChild)
	if heading == nil {
		return false
	}
	list := nextContent(heading.NextSibling)
	if list == nil || list.Type != html.ElementNode || nextContent(list.NextSibling) != nil {
		return false
	}
	if list.Data != "div" && list.Data != "ul" && list.Data != "ol" {
		return false
	}
	// Readability can wrap a heading in a paragraph.
	if heading.Data == "p" {
		heading = nextContent(heading.FirstChild)
		if heading == nil || nextContent(heading.NextSibling) != nil {
			return false
		}
	}
	if heading.Type != html.ElementNode || (heading.Data != "h2" && heading.Data != "h3") {
		return false
	}
	var title strings.Builder
	writeText(&title, heading)
	switch strings.ToLower(strings.TrimSpace(title.String())) {
	case "related articles", "related posts", "recommended articles", "recommended posts":
	default:
		return false
	}
	cards := 0
	for item := nextContent(list.FirstChild); item != nil; item = nextContent(item.NextSibling) {
		if item.Type != html.ElementNode || (item.Data != "li" && item.Data != "div" && item.Data != "article") {
			return false
		}
		linked := false
		for node := range item.Descendants() {
			if node.Type == html.ElementNode && node.Data == "a" && WebLink(attr(node, "href")) {
				linked = true
				break
			}
		}
		if !linked {
			return false
		}
		cards++
	}
	return cards >= 2
}
