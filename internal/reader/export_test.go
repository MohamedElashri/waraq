package reader

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/net/html"
)

func TestExportHTML(t *testing.T) {
	const source = `<head><link rel="stylesheet" href="https://remote.example/site.css"><meta http-equiv="refresh" content="0;url=https://remote.example/"></head><body>
	<h1>Sample &lt;news&gt;</h1><p dir="rtl">Article text</p>
	<a href="https://news.example/chapter#part">Further reading</a>
	<a href="javascript:alert(1)">Unsafe link</a>
	<a href="https://news.example/private?access_token=">Private link</a>
	<img src="/cached.png" srcset="https://remote.example/track 1x" alt="A &quot;picture&quot;" onerror="alert(1)">
	<img src="https://remote.example/missing.png" alt="Missing picture">
	<svg><image href="https://remote.example/svg-image"/></svg>
	<iframe src="https://remote.example/frame"></iframe><script>alert(1)</script>
	<style>body { background: url(https://remote.example/track); }</style>
	<video poster="https://remote.example/video"></video><object data="https://remote.example/object"></object>
	</body>`
	header := Header{Title: "Sample <news>", Feed: "Daily & Notes", Author: "Ada", Date: "16 Apr 2026",
		ArticleURL: "https://news.example/story", WebsiteURL: "https://news.example/", IconSize: 20, HideArticleDetails: true}
	saved, err := ExportHTML(source+"\xff", header, func(src string) []byte {
		if src == "/cached.png" {
			return []byte{1, 2, 3}
		}
		return nil
	})
	if err != nil || !utf8.ValidString(saved) {
		t.Fatalf("HTML export failed or produced invalid UTF-8: %v", err)
	}
	for _, expected := range []string{`<title>Sample &lt;news&gt;</title>`, `Daily &amp; Notes`, `By Ada, 16 Apr 2026`,
		`href="https://news.example/story"`, `href="https://news.example/chapter#part"`,
		`<p dir="rtl">Article text</p>`, `<i>[Missing picture]</i>`, `img-src data:`} {
		if !strings.Contains(saved, expected) {
			t.Errorf("HTML export missing %q", expected)
		}
	}
	if strings.Count(saved, "<h1>") != 1 || strings.Contains(saved, "remote.example") || strings.Contains(saved, "waraq-") || strings.Contains(saved, "access_token") {
		t.Fatal("HTML export contains duplicated metadata or a remote resource")
	}
	doc, err := html.Parse(strings.NewReader(saved))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		switch node.Data {
		case "script", "iframe", "object", "link", "video", "svg":
			t.Errorf("found unvetted %s element", node.Data)
		case "img":
			count++
			if attr(node, "src") != "data:image/png;base64,AQID" || attr(node, "alt") != `A "picture"` || attr(node, "onerror") != "" {
				t.Fatal("embedded image did not use only local data and escaped alt text")
			}
		}
	}
	if count != 1 {
		t.Fatalf("got %d embedded images, want one", count)
	}
}

func TestPrintHTML(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 64, 128))); err != nil {
		t.Fatal(err)
	}
	const original = "https://example.org/article"
	const source = `<p>Text before the image</p><img src="/figure.png" alt="Survey chart"><p>Text after the image</p>`
	printed, err := PrintHTML(source, Header{Title: "Sample", ArticleURL: original}, func(src string) []byte {
		if src == "/figure.png" {
			return data.Bytes()
		}
		return nil
	}, 32, 40)
	if err != nil || !strings.Contains(printed, `<p><img src="data:image/png;base64,`) ||
		!strings.Contains(printed, `alt="Survey chart" width="20" height="40"></p>`) ||
		!strings.Contains(printed, `<p class="original-url" dir="ltr"><a href="`+original+`">`+original+`</a></p>`) {
		t.Fatalf("print should fit the image in its own paragraph and include a visible source link, got %v", err)
	}
}
