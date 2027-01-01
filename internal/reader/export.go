package reader

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

const exportStyle = `
:root { color-scheme: light dark; }
body { max-inline-size: 72ch; margin: 3rem auto; padding: 0 1.25rem;
       font: 1.125rem/1.65 system-ui, sans-serif; overflow-wrap: anywhere; }
h1, h2, h3 { line-height: 1.2; }
h1 { margin: .2em 0; }
.article-header { margin-block-end: 2rem; }
.publisher, .published { margin: 0; font-size: .9em; }
img { max-inline-size: 100%; height: auto; }
pre { overflow: auto; }
blockquote { border-inline-start: .2em solid; margin-inline: 0; padding-inline-start: 1em; }
table { border-collapse: collapse; }
td, th { padding: .3em .6em; border: 1px solid; }
`

// ExportHTML renders the vetted article markup with a self-contained stylesheet.
// The optional image lookup supplies only local, re-encoded PNG bytes.
func ExportHTML(source string, header Header, image func(string) []byte) (string, error) {
	body, err := renderExport(source, header, markup{cache: true, embedPNG: func(src string) exportImage {
		if image == nil {
			return exportImage{}
		}
		return exportImage{data: image(src)}
	}})
	if err != nil {
		return "", err
	}
	title := strings.TrimSpace(header.Title)
	if title == "" {
		title = "Article"
	}
	return strings.ToValidUTF8(`<!doctype html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>`+html.EscapeString(title)+`</title>
<style>`+exportStyle+`</style>
</head>
<body><article dir="auto">`+body+`</article></body>
</html>
`, "\uFFFD"), nil
}

type exportImage struct {
	data          []byte
	width, height int
}

// PrintHTML prepares the same vetted article for Qt's paginated rich text,
// with inline pictures scaled to fit the provided printable dimensions.
func PrintHTML(source string, header Header, image func(string) []byte, width, height int) (string, error) {
	body, err := renderExport(source, header, markup{embedPNG: func(src string) exportImage {
		if image == nil {
			return exportImage{}
		}
		data := image(src)
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return exportImage{}
		}
		scale := min(1, float64(width)/float64(config.Width), float64(height)/float64(config.Height))
		return exportImage{data, max(1, int(float64(config.Width)*scale)), max(1, int(float64(config.Height)*scale))}
	}})
	return strings.ToValidUTF8(body, "\uFFFD"), err
}

func renderExport(source string, header Header, m markup) (string, error) {
	if !exportLink(header.WebsiteURL) {
		header.WebsiteURL = ""
	}
	if !exportLink(header.ArticleURL) {
		header.ArticleURL = ""
	}
	header.IconSize = 0
	header.BodyAlignment = ""
	header.HideArticleDetails = false
	return renderArticle(source, header, m)
}

func writeEmbeddedImage(out *strings.Builder, image exportImage, alt string) {
	out.WriteString(`<img src="data:image/png;base64,`)
	out.WriteString(base64.StdEncoding.EncodeToString(image.data))
	out.WriteString(`" alt="` + html.EscapeString(alt) + `"`)
	if image.width > 0 && image.height > 0 {
		fmt.Fprintf(out, ` width="%d" height="%d"`, image.width, image.height)
	}
	out.WriteByte('>')
}

var exportParameterSeparators = strings.NewReplacer("-", "", "_", "")

func exportLink(raw string) bool {
	if !WebLink(raw) {
		return false
	}
	u, _ := url.Parse(raw)
	params, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for parameter := range params {
		switch exportParameterSeparators.Replace(strings.ToLower(parameter)) {
		case "password", "passwd", "token", "accesstoken", "refreshtoken", "apikey", "auth", "authorization", "secret", "clientsecret":
			return false
		}
	}
	return true
}
