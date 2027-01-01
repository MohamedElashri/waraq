// Package opml reads and writes portable feed subscription lists.
package opml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/html/charset"

	"waraq/internal/reader"
)

const maxBytes = 8 << 20

var parameterSeparators = strings.NewReplacer("-", "", "_", "")

type Feed struct {
	Title, URL, Website, Folder string
}

type document struct {
	XMLName xml.Name `xml:"opml"`
	Version string   `xml:"version,attr"`
	Title   string   `xml:"head>title,omitempty"`
	Body    *body    `xml:"body"`
}

type body struct {
	Outlines []outline `xml:"outline"`
}

type outline struct {
	Text     string    `xml:"text,attr"`
	Title    string    `xml:"title,attr,omitempty"`
	Type     string    `xml:"type,attr,omitempty"`
	URL      string    `xml:"xmlUrl,attr,omitempty"`
	Website  string    `xml:"htmlUrl,attr,omitempty"`
	Children []outline `xml:"outline"`
}

// Read returns feeds and the number of entries without a usable feed URL.
func Read(r io.Reader) ([]Feed, int, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, 0, errors.New("could not read the OPML file")
	}
	if len(data) > maxBytes {
		return nil, 0, errors.New("the OPML file is larger than 8 MiB")
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = charset.NewReaderLabel
	var doc document
	if err := decoder.Decode(&doc); err != nil || doc.Body == nil {
		return nil, 0, errors.New("the file is not a valid OPML document")
	}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err == nil {
			switch token := token.(type) {
			case xml.Comment, xml.ProcInst:
				continue
			case xml.CharData:
				if strings.TrimSpace(string(token)) == "" {
					continue
				}
			}
		}
		return nil, 0, errors.New("the file is not a valid OPML document")
	}
	var feeds []Feed
	invalid := 0
	readOutlines(doc.Body.Outlines, "", &feeds, &invalid)
	return feeds, invalid, nil
}

func readOutlines(outlines []outline, folder string, feeds *[]Feed, invalid *int) {
	for _, entry := range outlines {
		address := strings.TrimSpace(entry.URL)
		title := strings.TrimSpace(entry.Title)
		if title == "" {
			title = strings.TrimSpace(entry.Text)
		}
		kind := strings.ToLower(strings.TrimSpace(entry.Type))
		childFolder := folder
		if address != "" || kind == "rss" || kind == "atom" {
			if URLKey(address) == "" {
				*invalid++
			} else {
				*feeds = append(*feeds, Feed{title, address, strings.TrimSpace(entry.Website), folder})
			}
		} else if title != "" && len(entry.Children) > 0 {
			childFolder = title
		}
		readOutlines(entry.Children, childFolder, feeds, invalid)
	}
}

// URLKey keeps path and query semantics while comparing subscription addresses.
// Return an empty key for addresses unsuitable for portable subscription lists.
func URLKey(address string) string {
	if !reader.WebLink(address) {
		return ""
	}
	u, _ := url.Parse(address)
	parameters, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return ""
	}
	for parameter := range parameters {
		switch parameterSeparators.Replace(strings.ToLower(parameter)) {
		case "password", "passwd", "token", "accesstoken", "refreshtoken", "apikey", "auth", "authorization", "secret", "clientsecret":
			return ""
		}
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	defaultPort := (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80")
	if port != "" && !defaultPort {
		u.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	} else {
		u.Host = host
	}
	u.Fragment, u.RawFragment = "", ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}

// Write emits an OPML 2.0 document, skipping unusable feed addresses.
func Write(w io.Writer, feeds []Feed) (int, error) {
	doc := document{Version: "2.0", Title: "Waraq subscriptions", Body: &body{}}
	folders := make(map[string]int)
	skipped := 0
	for _, feed := range feeds {
		if URLKey(feed.URL) == "" {
			skipped++
			continue
		}
		website := feed.Website
		if URLKey(website) == "" {
			website = ""
		}
		title := feed.Title
		if title == "" {
			title = feed.URL
		}
		entry := outline{Text: title, Title: title, Type: "rss", URL: feed.URL, Website: website}
		if feed.Folder == "" {
			doc.Body.Outlines = append(doc.Body.Outlines, entry)
			continue
		}
		i, ok := folders[feed.Folder]
		if !ok {
			i = len(doc.Body.Outlines)
			folders[feed.Folder] = i
			doc.Body.Outlines = append(doc.Body.Outlines, outline{Text: feed.Folder})
		}
		folder := &doc.Body.Outlines[i]
		folder.Children = append(folder.Children, entry)
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return 0, err
	}
	encoder := xml.NewEncoder(w)
	encoder.Indent("", "  ")
	return skipped, encoder.Encode(doc)
}
