package reader

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestIsRTL(t *testing.T) {
	for text, rtl := range map[string]bool{
		"2026: وَرَقٌ (Linux)":        true,
		"١٢٫٥٠ Qt 6 وَرَقٌ":           false,
		"\u2066Qt 6\u2069 تَجْرِبَةٌ": true,
		"\u2067وَرَقٌ\u2069 Linux":    false,
		"\u064e 123":                  false,
		"123 שלום":                    true,
	} {
		if IsRTL(text) != rtl {
			t.Errorf("unexpected base direction for %q", text)
		}
	}
}

func TestDirectionalMarkup(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`<section dir="RTL"><p dir="auto">123 <b>Qt</b> وَرَقٌ</p></section>`,
			`<div dir="rtl"><p dir="ltr">123 <b>Qt</b> وَرَقٌ</p></div>`},
		{`<p dir="auto"><script>hidden</script><bdi>ABC</bdi> وَرَقٌ</p>`,
			"<p dir=\"rtl\"><span>\u2066ABC\u2069</span> وَرَقٌ</p>"},
		{`<p dir="auto"><span dir="rtl">وَرَقٌ</span> 42 English</p>`,
			"<p dir=\"ltr\"><span>\u2067وَرَقٌ\u2069</span> 42 English</p>"},
		{`<p dir='rtl" onclick="bad'>Text</p>`, "<p>Text</p>"},
		{`<p>اُكْتُبْ <code>go test ./...</code>.</p>`,
			"<p dir=\"rtl\">اُكْتُبْ <code>\u2066go test ./...\u2069</code>.</p>"},
		{`اُكْتُبْ <code>go test ./...</code><p>English</p>`,
			"اُكْتُبْ <code>\u2066go test ./...\u2069</code><p>English</p>"},
		{`<div>اِقْرَأْ <a href="https://example.org/">example.org/</a>.</div>`,
			"<div>اِقْرَأْ <a href=\"https://example.org/\">\u2066example.org/\u2069</a>.</div>"},
	} {
		got, err := HTML(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("rendered %q as %q, want %q (%v)", tc.input, got, tc.want, err)
		}
	}
}

func TestCachedDirection(t *testing.T) {
	const input = `<p dir="auto"><bdi>Qt</bdi> أَخْبَارٌ <a dir="ltr" href="https://example.org">v2.0</a></p>`
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	markup{cache: true}.writeNode(&out, doc, "")
	if got := Text(out.String()); got != "Qt أَخْبَارٌ v2.0" {
		t.Fatalf("unexpected cached text %q", got)
	}
	cached, err := HTML(out.String())
	direct, directErr := HTML(input)
	if err != nil || directErr != nil || direct != cached || strings.Count(cached, "\u2066") != 2 {
		t.Fatalf("cached %q and direct %q should preserve both isolates", cached, direct)
	}
}

func TestRTLTableCache(t *testing.T) {
	const input = `<table dir="rtl"><tr><th>الأول</th><th>الثاني</th></tr><tr><td>2008-2025</td><td>ج</td></tr></table>`
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	markup{cache: true}.writeNode(&out, doc, "")
	if out.String() != input {
		t.Fatalf("cache reordered table cells or added controls: %q", out.String())
	}
	got, err := HTML(out.String())
	if err != nil || !strings.Contains(got, "<th>الثاني</th><th>الأول</th>") ||
		!strings.Contains(got, "<td>ج</td><td>\u20662008-2025\u2069</td>") {
		t.Fatalf("incorrect RTL table rendering: %q (%v)", got, err)
	}
}
