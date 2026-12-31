package reader

import (
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Text extracts a single line of plain text for search and article previews.
func Text(src string) string {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return ""
	}
	var out strings.Builder
	writeText(&out, doc)
	return strings.Join(strings.Fields(out.String()), " ")
}

// Preview skips repeated feed metadata without changing the searchable text.
func Preview(text, feed, title, author string, published time.Time) string {
	text = strings.TrimPrefix(text, feed+" "+title+" ")
	text = strings.TrimPrefix(text, title+" ")
	if rest, ok := cutByline(text, author, published.Local()); ok {
		return rest
	}
	return text
}

// Require both the full author list and a matching date. A name alone
// could just as easily be the subject of the opening sentence.
func cutByline(text, author string, published time.Time) (string, bool) {
	author = strings.TrimSpace(author)
	if author == "" || published.IsZero() {
		return "", false
	}
	line := strings.TrimPrefix(text, "By ")
	rest, ok := strings.CutPrefix(line, author+" ")
	if !ok {
		// FreshRSS separates authors with semicolons even when the
		// original feed uses a comma-separated list.
		rest, ok = strings.CutPrefix(line, strings.ReplaceAll(author, "; ", ", ")+" ")
		if !ok {
			return "", false
		}
	}
	for _, format := range []string{"2 January 2006", "2 Jan 2006", "January 2, 2006", time.DateOnly} {
		date := published.Format(format)
		if rest == date {
			return "", true
		}
		if body, ok := strings.CutPrefix(rest, date+" "); ok {
			return body, true
		}
	}
	return "", false
}

func writeText(out *strings.Builder, n *html.Node) {
	if n.Type == html.TextNode {
		out.WriteString(n.Data)
		return
	}
	if n.Type == html.ElementNode {
		if n.Namespace != "" {
			return
		}
		switch n.Data {
		case "head", "script", "style", "iframe", "object", "template":
			return
		case "br", "hr", "p", "div", "section", "article", "blockquote", "pre",
			"h1", "h2", "h3", "h4", "h5", "h6", "li", "dt", "dd", "th", "td",
			"figure", "figcaption", "header", "footer":
			// Block boundaries separate words, inline markup can split a word.
			out.WriteByte(' ')
			defer out.WriteByte(' ')
		}
	}
	for child := range n.ChildNodes() {
		writeText(out, child)
	}
}
