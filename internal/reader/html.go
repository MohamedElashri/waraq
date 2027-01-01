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
	WebsiteURL, ArticleURL    string
	IconSize                  int
	BodyAlignment             string
	HideArticleDetails        bool
}

// InlineImage maps an untrusted source to an already decoded local resource.
// Returning a zero width keeps the original alt-text placeholder.
type InlineImage func(src string) (id, width, height int)

func RenderArticle(src string, header Header, image InlineImage) (string, error) {
	return renderArticle(src, header, markup{image: image})
}

func renderArticle(src string, header Header, m markup) (string, error) {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", err
	}
	var out strings.Builder
	first := leadingContent(doc)
	feed, title := header.Feed, header.Title
	website := websiteURL(header.WebsiteURL, header.ArticleURL)
	author := strings.TrimSpace(header.Author)
	if strings.EqualFold(author, strings.TrimSpace(feed)) {
		author = ""
	}
	showAuthor := author != "" && !header.HideArticleDetails
	showDate := header.Date != "" && !header.HideArticleDetails
	showSource := m.embedPNG != nil && !m.cache && header.ArticleURL != ""
	hasHeader := feed != "" || title != "" || showAuthor || showDate || showSource || headingText(first) != ""
	if hasHeader {
		out.WriteString(`<div class="article-header">`)
	}
	if feed != "" {
		out.WriteString(`<p class="publisher">`)
		if size := header.IconSize; size > 0 {
			side := "right"
			if IsRTL(feed) {
				side = "left"
			}
			fmt.Fprintf(&out, `<img src="%s" width="%d" height="%d" align="%s" alt="">`, HeaderIcon, size, size, side)
		}
		if title != "" && headingText(first) == feed && headingText(nextContent(first.NextSibling)) == title {
			linkHeading(first, website)
			for child := range first.ChildNodes() {
				m.writeNode(&out, child, "")
			}
			next := nextContent(first.NextSibling)
			first.Parent.RemoveChild(first)
			first = next
		} else {
			out.WriteString(headerLabel(m.displayText(feed), website))
		}
		out.WriteString("</p>")
	}
	if heading := headingText(first); heading != "" && (heading == title || title == "") {
		linkHeading(first, header.ArticleURL)
		m.writeNode(&out, first, "")
		first.Parent.RemoveChild(first)
	} else if title != "" {
		out.WriteString("<h1>" + headerLabel(m.displayText(title), header.ArticleURL) + "</h1>")
	}
	if showAuthor || showDate {
		align := ""
		if IsRTL(title) {
			align = ` align="right"`
		}
		out.WriteString(`<p class="published"` + align + ">")
		if showAuthor {
			out.WriteString("By " + html.EscapeString(m.displayText(author)))
		}
		if showAuthor && showDate {
			out.WriteString(", ")
		}
		if showDate {
			out.WriteString(html.EscapeString(header.Date))
		}
		out.WriteString("</p>")
	}
	if showSource {
		out.WriteString(`<p class="original-url" dir="ltr">` + headerLabel(header.ArticleURL, header.ArticleURL) + "</p>")
	}
	if hasHeader {
		out.WriteString("</div>")
	}
	if author != "" && header.Date != "" {
		removeRepeatedByline(leadingContent(doc), author, header.Date)
	}
	switch header.BodyAlignment {
	case "left", "right", "center", "justify":
		out.WriteString(`<div align="` + header.BodyAlignment + `">`)
		m.writeNode(&out, doc, "")
		out.WriteString("</div>")
	default:
		m.writeNode(&out, doc, "")
	}
	return out.String(), nil
}

func websiteURL(site, article string) string {
	if WebLink(site) {
		return site
	}
	if !WebLink(article) {
		return ""
	}
	u, _ := url.Parse(article)
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

func headerLabel(text, href string) string {
	label := html.EscapeString(text)
	if label == "" || !WebLink(href) {
		return label
	}
	return `<a href="` + html.EscapeString(href) + `">` + label + "</a>"
}

// Keep the heading's inline formatting when supplying its own destination.
func linkHeading(n *html.Node, href string) {
	if !WebLink(href) {
		return
	}
	link := &html.Node{Type: html.ElementNode, Data: "a", Attr: []html.Attribute{{Key: "href", Val: href}}}
	for n.FirstChild != nil {
		child := n.FirstChild
		n.RemoveChild(child)
		link.AppendChild(child)
	}
	n.AppendChild(link)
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
	image    InlineImage
	cache    bool
	dir      string
	embedPNG func(string) exportImage
}

func (m markup) writeNode(out *strings.Builder, n *html.Node, link string) {
	if n.Type == html.TextNode {
		out.WriteString(html.EscapeString(m.displayText(n.Data)))
		return
	}
	if n.Type == html.ElementNode {
		if n.Namespace != "" || (m.cache && m.embedPNG == nil && recommendations(n)) {
			return
		}
		tag := n.Data
		dir := direction(n)
		block := false
		switch tag {
		case "head", "script", "style", "iframe", "object", "template":
			return
		case "img":
			alt := strings.TrimSpace(attr(n, "alt"))
			if alt == "" {
				alt = "Image unavailable"
			}
			if m.embedPNG != nil {
				if image := m.embedPNG(attr(n, "src")); len(image.data) > 0 {
					if !m.cache && n.Parent != nil {
						switch n.Parent.Data {
						case "article", "body", "div", "figure", "picture", "section":
							// Qt otherwise lays out a bare image on the preceding text line.
							out.WriteString("<p>")
							defer out.WriteString("</p>")
						}
					}
					writeEmbeddedImage(out, image, alt)
					return
				}
			} else if m.cache {
				// Source URLs are data for the image policy, never Qt resources.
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
			if href := attr(n, "href"); link == "" && WebLink(href) && (m.embedPNG == nil || exportLink(href)) {
				link = "<a href=\"" + html.EscapeString(href) + "\""
				if m.cache && dir != "" {
					link += " dir=\"" + dir + "\""
				}
				link += ">"
				out.WriteString(link)
				defer out.WriteString("</a>")
			}
			tag = ""
		case "html", "body", "article", "section":
			// Retain the direction of wrappers Qt does not understand.
			if dir == "" {
				tag = ""
				break
			}
			tag = "div"
			fallthrough
		case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre",
			"ol", "ul", "li", "table", "tr", "td", "th":
			block = true
		case "bdi":
			tag = "span"
		case "em", "i", "strong", "b", "u", "s", "sub", "sup", "code", "span":
		default:
			tag, dir = "", ""
		}

		if !m.cache {
			dir = m.displayDirection(n, dir)
		}
		if tag != "" {
			out.WriteString("<" + tag)
			// Paragraph spacing percentages otherwise add a fraction of the
			// whole image height beneath a standalone picture.
			if m.image != nil && (tag == "p" || tag == "div") && pictureBlock(n) {
				out.WriteString(` class="picture"`)
			}
			if dir != "" && (block || m.cache) {
				out.WriteString(" dir=\"" + dir + "\"")
			}
			out.WriteString(">")
			defer out.WriteString("</" + tag + ">")
		}
		if !m.cache && dir != "" {
			m.dir = dir
			if !block {
				// Qt applies dir to blocks only. Isolate inline runs at display
				// time so punctuation stays with its own text.
				if dir == "rtl" {
					out.WriteString("\u2067")
				} else {
					out.WriteString("\u2066")
				}
				defer out.WriteString("\u2069")
			}
		}
	}
	// Qt lays out table cells left to right even with dir=rtl. Mirror just
	// the columns at display time, keeping row and cached text order intact.
	if !m.cache && n.Type == html.ElementNode && n.Data == "tr" && m.dir == "rtl" {
		for child := n.LastChild; child != nil; child = child.PrevSibling {
			m.writeNode(out, child, link)
		}
		return
	}
	// Feeds can mix bare text and inline markup without a paragraph.
	// Use its direction for commands and links, never for a later block.
	inline := m
	for child := range n.ChildNodes() {
		if !m.cache && inline.dir == "" && child.Type == html.TextNode {
			inline.dir = firstStrong(child.Data)
		}
		if child.Type == html.ElementNode && (child.Data == "code" || child.Data == "a") {
			inline.writeNode(out, child, link)
		} else {
			m.writeNode(out, child, link)
		}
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
