package reader

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/bidi"
)

// IsRTL follows the first strong character outside directional isolates.
// Digits, punctuation and Arabic vowel marks cannot set paragraph direction.
func IsRTL(text string) bool {
	return firstStrong(text) == "rtl"
}

func firstStrong(text string) string {
	depth := 0
	for _, r := range text {
		p, _ := bidi.LookupRune(r)
		switch p.Class() {
		case bidi.LRI, bidi.RLI, bidi.FSI:
			depth++
		case bidi.PDI:
			if depth > 0 {
				depth--
			}
		case bidi.L, bidi.R, bidi.AL:
			if depth == 0 {
				if p.Class() == bidi.L {
					return "ltr"
				}
				return "rtl"
			}
		}
	}
	return ""
}

// Only the three HTML directions may reach the rich text parser.
func direction(n *html.Node) string {
	switch d := strings.ToLower(attr(n, "dir")); d {
	case "rtl", "ltr", "auto":
		return d
	}
	if n.Data == "bdi" {
		return "auto"
	}
	return ""
}

// Isolated descendants and hidden content do not determine their parent's
// direction. Qt does not resolve dir=auto inside an explicitly directed block.
func contentDirection(n *html.Node) string {
	for c := range n.ChildNodes() {
		if c.Type == html.TextNode {
			if d := firstStrong(c.Data); d != "" {
				return d
			}
		} else if c.Type == html.ElementNode && c.Namespace == "" && direction(c) == "" {
			switch c.Data {
			case "head", "script", "style", "iframe", "object", "template":
				continue
			}
			if d := contentDirection(c); d != "" {
				return d
			}
		}
	}
	return ""
}

func (m markup) displayDirection(n *html.Node, dir string) string {
	if dir == "auto" {
		if d := contentDirection(n); d != "" {
			return d
		}
		if m.dir != "" {
			return m.dir
		}
		return "ltr"
	}
	if dir != "" {
		return dir
	}
	switch n.Data {
	case "p", "li", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6":
		// In unmarked paragraphs a leading isolated name must not
		// determine the base direction of the rest of the text.
		if m.dir == "" && contentDirection(n) == "rtl" {
			return "rtl"
		}
	case "a":
		// Isolate URL labels, but leave ordinary linked prose alone.
		if n.FirstChild == nil || !strings.ContainsAny(n.FirstChild.Data, "/?.") {
			return ""
		}
		fallthrough
	case "code":
		if m.dir == "rtl" && contentDirection(n) == "ltr" {
			return "ltr"
		}
	}
	return ""
}

// A hyphen or en dash can separate two number runs in Arabic text.
// Isolate the whole range so the start and end stay in source order.
var numberRange = regexp.MustCompile(`\p{Nd}+(?:[-\x{2013}]\p{Nd}+)+`)

// IsolateRanges keeps numeric ranges together in a right-to-left line.
// Only use the result for display, never for cached or searchable text.
func IsolateRanges(text string) string {
	if !strings.ContainsAny(text, "-\u2013") {
		return text
	}
	return numberRange.ReplaceAllString(text, "\u2066$0\u2069")
}

func (m markup) displayText(text string) string {
	if !m.cache && (m.dir == "rtl" || m.dir == "" && IsRTL(text)) {
		return IsolateRanges(text)
	}
	return text
}
