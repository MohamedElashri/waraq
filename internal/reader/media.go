package reader

import (
	"mime"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

type MediaLink struct {
	URL, Kind string
}

// ArticleMedia returns explicitly supplied audio and video in article order.
// Enclosures take priority over the same URL in the feed's HTML.
func ArticleMedia(body, original string, enclosures []MediaLink) []MediaLink {
	const maxLinks, maxMarkup, maxURL = 12, 512 << 10, 8192
	var links []MediaLink
	base, _ := url.Parse(original)
	add := func(raw, kind string, relative bool) bool {
		raw = strings.TrimSpace(raw)
		kind = mediaKind(kind)
		if raw == "" || len(raw) > maxURL || kind == "" || strings.HasPrefix(raw, "#") {
			return false
		}
		link, err := url.Parse(raw)
		if err != nil {
			return false
		}
		if relative && !link.IsAbs() && WebLink(original) {
			link = base.ResolveReference(link)
		}
		raw = link.String()
		if len(raw) > maxURL || !WebLink(raw) {
			return false
		}
		for _, existing := range links {
			if existing.URL == raw {
				return true
			}
		}
		links = append(links, MediaLink{URL: raw, Kind: kind})
		return true
	}
	for _, entry := range enclosures {
		add(entry.URL, entry.Kind, false)
		if len(links) == maxLinks {
			return links
		}
	}
	if body == "" {
		return links
	}
	doc, err := html.Parse(strings.NewReader(body[:min(len(body), maxMarkup)]))
	if err != nil {
		return links
	}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Namespace != "" {
				return
			}
			switch n.Data {
			case "head", "script", "style", "iframe", "object", "embed", "template":
				return
			case "audio", "video":
				if add(attr(n, "src"), n.Data, true) {
					return
				}
				for child := range n.ChildNodes() {
					if child.Type == html.ElementNode && child.Data == "source" &&
						add(attr(child, "src"), n.Data, true) {
						return
					}
				}
			case "a":
				kind := attr(n, "type")
				if kind == "" {
					kind = attr(n, "data-type")
				}
				if kind == "" {
					kind = attr(n, "data-medium")
				}
				add(attr(n, "href"), kind, true)
			}
		}
		for child := n.FirstChild; child != nil && len(links) < maxLinks; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	return links
}

func mediaKind(value string) string {
	mediaType, _, err := mime.ParseMediaType(value)
	if err == nil {
		kind, _, _ := strings.Cut(mediaType, "/")
		if kind == "audio" || kind == "video" {
			return kind
		}
	}
	return ""
}
