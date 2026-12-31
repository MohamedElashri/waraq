// Package reader prepares untrusted feed HTML for Qt rich text.
package reader

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// The header icon is always a document-local resource supplied by the UI.
const HeaderIcon = "waraq-feed:icon"

type Header struct {
	Feed, Author, Title, Date string
	IconSize                  int
}

// InlineImage maps an untrusted source to an already decoded local resource.
// Returning a zero width keeps the original alt-text placeholder.
type InlineImage func(src string) (id, width, height int)

func RenderArticle(src string, header Header, image InlineImage) (string, error) {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", err
	}
	var out strings.Builder
	m := markup{image: image}
	first := leadingContent(doc)
	feed, title := header.Feed, header.Title
	author := strings.TrimSpace(header.Author)
	if strings.EqualFold(author, strings.TrimSpace(feed)) {
		author = ""
	}
	if feed != "" || author != "" {
		if feed == "" || author == "" {
			// Leave room for a late publisher icon even without a byline.
			out.WriteString(`<p class="publisher">`)
		} else {
			out.WriteString(`<p class="source">`)
		}
		if size := header.IconSize; size > 0 {
			fmt.Fprintf(&out, `<img src="%s" width="%d" height="%d" align="right" alt="">`, HeaderIcon, size, size)
		}
		if feed != "" && title != "" && headingText(first) == feed && headingText(nextContent(first.NextSibling)) == title {
			for child := range first.ChildNodes() {
				m.writeNode(&out, child, "")
			}
			next := nextContent(first.NextSibling)
			first.Parent.RemoveChild(first)
			first = next
		} else {
			out.WriteString(html.EscapeString(feed))
		}
		if author != "" {
			if feed != "" {
				out.WriteString("<br>")
			}
			out.WriteString(`<span class="byline">By ` + html.EscapeString(author) + "</span>")
		}
		out.WriteString("</p><hr>")
	}
	if heading := headingText(first); heading != "" && (heading == title || title == "") {
		m.writeNode(&out, first, "")
		first.Parent.RemoveChild(first)
	} else if title != "" {
		out.WriteString("<h1>" + html.EscapeString(title) + "</h1>")
	}
	if date := header.Date; date != "" {
		out.WriteString(`<p class="published">` + html.EscapeString(date) + "</p>")
		if author != "" {
			removeRepeatedByline(leadingContent(doc), author, date)
		}
	}
	m.writeNode(&out, doc, "")
	return out.String(), nil
}

// Drop only a complete leading paragraph. Preserve linked credits, images
// and any additional prose, even when the visible text starts the same way.
func removeRepeatedByline(n *html.Node, author, date string) {
	if n == nil || n.Type != html.ElementNode || n.Data != "p" {
		return
	}
	for child := range n.ChildNodes() {
		if child.Type == html.ElementNode && child.Data != "br" {
			return
		}
	}
	published, err := time.Parse("2 Jan 2006, 15:04", date)
	if err != nil {
		return
	}
	var text strings.Builder
	writeText(&text, n)
	if rest, ok := cutByline(strings.Join(strings.Fields(text.String()), " "), author, published); ok && rest == "" {
		n.Parent.RemoveChild(n)
	}
}

func nextContent(n *html.Node) *html.Node {
	for ; n != nil; n = n.NextSibling {
		if n.Type == html.CommentNode || (n.Type == html.TextNode && strings.TrimSpace(n.Data) == "") {
			continue
		}
		return n
	}
	return nil
}

func leadingContent(doc *html.Node) *html.Node {
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "body" {
			continue
		}
		child := nextContent(n.FirstChild)
		for child != nil && child.Type == html.ElementNode && child.Data == "div" {
			child = nextContent(child.FirstChild)
		}
		return child
	}
	return nil
}

func headingText(n *html.Node) string {
	if n == nil || n.Type != html.ElementNode || n.Data != "h1" || n.Namespace != "" {
		return ""
	}
	var text strings.Builder
	writeText(&text, n)
	return strings.TrimSpace(text.String())
}

type markup struct {
	image InlineImage
	cache bool
}

func (m markup) writeNode(out *strings.Builder, n *html.Node, link string) {
	if n.Type == html.TextNode {
		out.WriteString(html.EscapeString(n.Data))
		return
	}
	if n.Type == html.ElementNode {
		if n.Namespace != "" || (m.cache && recommendations(n)) {
			return
		}
		switch n.Data {
		case "head", "script", "style", "iframe", "object", "template":
			return
		case "img":
			alt := strings.TrimSpace(attr(n, "alt"))
			if alt == "" {
				alt = "Image unavailable"
			}
			// Source URLs are data for the image policy, never Qt resources.
			if m.cache {
				if src := attr(n, "src"); WebLink(src) {
					fmt.Fprintf(out, `<img src="%s" alt="%s">`, html.EscapeString(src), html.EscapeString(alt))
					return
				}
			}
			if m.image != nil {
				id, w, h := m.image(attr(n, "src"))
				if w > 0 && h > 0 {
					// Split an enclosing link so clicking an image enlarges it locally.
					if link != "" {
						out.WriteString("</a>")
					}
					fmt.Fprintf(out, `<a href="waraq-image:%d"><img src="waraq-image:%d" width="%d" height="%d" alt="%s"></a>`, id, id, w, h, html.EscapeString(alt))
					out.WriteString(link)
					return
				}
			}
			out.WriteString("<i>[" + html.EscapeString(alt) + "]</i>")
			return
		case "br", "hr":
			out.WriteString("<" + n.Data + ">")
			return
		case "a":
			if href := attr(n, "href"); WebLink(href) {
				link = "<a href=\"" + html.EscapeString(href) + "\">"
				out.WriteString(link)
				defer out.WriteString("</a>")
			}
		case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote",
			"em", "i", "strong", "b", "u", "s", "sub", "sup", "pre", "code",
			"ol", "ul", "li", "table", "tr", "td", "th", "span":
			out.WriteString("<" + n.Data)
			// Paragraph spacing percentages otherwise add a fraction of the
			// whole image height beneath a standalone picture.
			if m.image != nil && (n.Data == "p" || n.Data == "div") && pictureBlock(n) {
				out.WriteString(` class="picture"`)
			}
			if dir := attr(n, "dir"); dir == "rtl" || dir == "ltr" {
				out.WriteString(" dir=\"" + dir + "\"")
			}
			out.WriteString(">")
			defer out.WriteString("</" + n.Data + ">")
		}
	}
	for child := range n.ChildNodes() {
		m.writeNode(out, child, link)
	}
}

func pictureBlock(n *html.Node) bool {
	child := nextContent(n.FirstChild)
	if child == nil || nextContent(child.NextSibling) != nil {
		return false
	}
	if child.Data == "a" {
		child = nextContent(child.FirstChild)
	}
	return child != nil && child.Type == html.ElementNode && child.Data == "img"
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val
		}
	}
	return ""
}

func WebLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") &&
		u.Hostname() != "" && u.User == nil
}
