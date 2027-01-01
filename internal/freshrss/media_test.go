package freshrss

import (
	"slices"
	"testing"
)

func TestDecodePageEnclosures(t *testing.T) {
	page, err := decodePage([]byte(`{"items":[
		{"id":"one","enclosure":[
			{"href":"https://example.org/audio?a=1&b=2","type":"audio/mpeg","length":1048576},
			{"href":"https://example.org/clip","type":"video"}]},
		{"id":"two","enclosure":{"unexpected":true}},
		{"id":"three"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Enclosure{
		{Href: "https://example.org/audio?a=1&b=2", Type: "audio/mpeg"},
		{Href: "https://example.org/clip", Type: "video"},
	}
	if len(page.Items) != 3 || !slices.Equal(page.Items[0].Enclosures, want) ||
		len(page.Items[1].Enclosures) != 0 || len(page.Items[2].Enclosures) != 0 {
		t.Fatalf("unexpected API article list: %+v", page)
	}
}
