package images

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestSource(t *testing.T) {
	const base = "https://example.org/stories/one"
	for raw, want := range map[string]string{
		"../photo.png#top":          "https://example.org/photo.png",
		" //cdn.example.org/p.jpg ": "https://cdn.example.org/p.jpg",
		"image.png?size=2":          "https://example.org/stories/image.png?size=2",
		"file:///tmp/x":             "", "data:text/html,test": "", "http://example.org/a": "",
		"waraq-image:1": "", "#top": "", "": "", "https://localhost/a": "",
	} {
		if got := Source(raw, base); got != want {
			t.Errorf("Source(%q) = %q, want %q", raw, got, want)
		}
	}
	if Source("image.png", "") != "" || Source("image.png", "file:///tmp/x") != "" {
		t.Fatal("accepted relative source with no web origin")
	}
}

func TestDecode(t *testing.T) {
	pic := image.NewRGBA(image.Rect(0, 0, 23, 12))
	var jpg, pngData, gifData bytes.Buffer
	for _, err := range []error{jpeg.Encode(&jpg, pic, nil), png.Encode(&pngData, pic), gif.Encode(&gifData, pic, nil)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	// A lossless 23 by 12 WebP, encoded once because Go's WebP package is decoder-only.
	webp, err := base64.StdEncoding.DecodeString("UklGRjQAAABXRUJQVlA4TCgAAAAvFsACAA9wJPTP/h/Udv5jCYraNmLK4Ojer9BvDwgR/Q8zdoF+zGhG")
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{jpg.Bytes(), pngData.Bytes(), gifData.Bytes(), webp} {
		if got := Decode(data, 23*12); got == nil || got.Bounds() != pic.Bounds() {
			t.Fatal("expected decoded raster")
		}
		if Decode(data, 23*12-1) != nil || Decode(data[:len(data)/2], 1000) != nil {
			t.Fatal("accepted image over pixel budget or truncated file")
		}
	}
	if Decode([]byte("<svg/>"), 1000) != nil || Decode(make([]byte, MaxBytes+1), 1000) != nil {
		t.Fatal("accepted non-raster or oversized data")
	}
}
