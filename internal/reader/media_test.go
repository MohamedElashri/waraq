package reader

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestArticleMedia(t *testing.T) {
	const root = "https://example.org"
	markup := `
		<audio src="/podcast"></audio>
		<video src="data:video/mp4,abc"><source src="/feature"><source src="/alternate"></video>
		<a href="bonus" type="AuDiO/MPEG ; codecs=mp3">Audio</a>
		<a href="//cdn.example.org/interview" data-type="video/mp4">Interview</a>
		<a href="/untagged.mp3">Ordinary link</a>
		<audio src="file:///tmp/media"></audio><video src="javascript:click()"></video>
		<iframe src="/embedded"><video src="/iframe-video"></video></iframe>
		<template><audio src="/template"></audio></template>
		<picture><source src="/image"></picture><video><track src="/captions"></video>`
	enclosures := []MediaLink{
		{root + "/podcast", "audio/mpeg"}, {root + "/typed-video", "video"},
		{root + "/photo", "image/jpeg"}, {"/relative-enclosure", "audio"},
		{"https://user@example.org/invalid", "video/mp4"},
	}
	want := []MediaLink{
		{root + "/podcast", "audio"}, {root + "/typed-video", "video"}, {root + "/feature", "video"},
		{root + "/story/bonus", "audio"}, {"https://cdn.example.org/interview", "video"},
	}
	if got := ArticleMedia(markup, root+"/story/one", enclosures); !slices.Equal(got, want) {
		t.Fatalf("article media = %v, want %v", got, want)
	}
	if got := ArticleMedia(`<audio src="track"></audio><video src="//cdn.example.org/movie"></video>`, "file:///tmp/article", nil); len(got) != 0 {
		t.Fatalf("relative media resolved without a usable article origin: %v", got)
	}
	var body strings.Builder
	for i := range 20 {
		fmt.Fprintf(&body, `<audio src="%s/track/%d"></audio>`, root, i)
	}
	if got := ArticleMedia(body.String(), root, nil); len(got) != 12 {
		t.Fatalf("expected a bounded media list, got %d links", len(got))
	}
}
