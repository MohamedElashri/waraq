package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func TestThumbnailSources(t *testing.T) {
	const root = "https://images.example.org"
	key := thumbnailKey{
		original: root + "/stories/one",
		html: `<template><img src="/hidden"></template><img src="file:///tmp/no">
			<IMG SRC="cover.png#hero"><img src="cover.png"><img src="/fallback.png">`,
		readerHTML: `<img src="/article.png">`,
	}
	want := []string{root + "/stories/cover.png", root + "/fallback.png", root + "/article.png"}
	if got := thumbnailSources(key); !slices.Equal(got, want) {
		t.Fatalf("representative image candidates = %v, want %v", got, want)
	}
	key.html = ""
	if got := thumbnailSources(key); !slices.Equal(got, want[2:]) {
		t.Fatalf("reader-only image candidates = %v, want %v", got, want[2:])
	}
}

func checkTimelineThumbnails(t *testing.T) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	ctx := t.Context()
	const root = "https://example.org"
	items := []store.Article{
		{ID: "cached", Title: "Cached image", Published: 3, URL: root + "/post",
			HTML: `<img src="/missing.png"><img src="/pixel.png"><img src="/picture.png">`},
		{ID: "other", Title: "Image in a different account", Published: 2, URL: root + "/post",
			HTML: `<img src="/other.png">`},
		{ID: "plain", Title: "Text only", Published: 1, HTML: "Example text"},
	}
	library, err := db.Import(ctx, root, "reader", nil, items)
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.Import(ctx, root, "another-reader", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var data, pixel bytes.Buffer
	if err = png.Encode(&pixel, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 220, G: 12, B: 44, A: 255}), image.Point{}, draw.Src)
	if err = png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	for _, img := range []struct {
		account int64
		path    string
		data    []byte
	}{
		{library.ID, "/pixel.png", pixel.Bytes()},
		{library.ID, "/picture.png", data.Bytes()},
		{other.ID, "/other.png", data.Bytes()},
	} {
		if err = db.SaveImage(ctx, img.account, root+img.path, img.data); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Activate(library.ID); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	var calls atomic.Int32
	s.db = db
	s.pictures.fetch = func(_ context.Context, raw string) ([]byte, error) {
		calls.Add(1)
		if raw != root+"/other.png" {
			return nil, context.Canceled
		}
		return data.Bytes(), nil
	}
	s.Resize(1200, 760)
	s.showLibrary(library)
	first, second := s.list.Item(0), s.list.Item(1)
	firstHeight, secondHeight := first.SizeHint().Height(), second.SizeHint().Height()
	thumbs := &s.pictures.thumbnails
	get := func(id string) *qt.QImage {
		if entry := thumbs.entries[id]; entry != nil {
			return entry.Value.(thumbnailEntry).img
		}
		return nil
	}
	waitForGUI(t, func() bool {
		return thumbs.entries["cached"] != nil && thumbs.entries["other"] != nil && thumbs.entries["plain"] != nil
	})
	cached := get("cached")
	if cached == nil || cached.Width() != thumbnailPixelSize || cached.Height() != thumbnailPixelSize ||
		get("other") != nil || get("plain") != nil || calls.Load() != 0 {
		t.Fatal("thumbnail did not use only a representative image in the current account cache")
	}
	if first.SizeHint().Height() != firstHeight || second.SizeHint().Height() != secondHeight {
		t.Fatal("thumbnail changed article row height")
	}
	drewThumbnail := func() bool {
		rect := s.list.VisualItemRect(first)
		shot := s.list.Viewport().GrabWithRectangle(rect).ToImage()
		return shot.Pixel(shot.Width()-shot.Height()/2, shot.Height()/2)&0xffffff == 0xdc0c2c
	}
	if !drewThumbnail() {
		t.Fatal("cached thumbnail was not painted at the trailing edge of the article")
	}
	action := timelineAction(t, s, "Show Article Thumbnails")
	if !action.IsChecked() {
		t.Fatal("cached thumbnails are not enabled by default")
	}
	action.Trigger()
	if !s.timeline.HideThumbnails || len(thumbs.entries) != 0 || drewThumbnail() {
		t.Fatal("disabling thumbnails did not remove the image from the timeline")
	}
	action.Trigger()
	waitForGUI(t, func() bool { return get("cached") != nil && thumbs.entries["other"] != nil })
	s.previewRow(1)
	waitForGUI(t, func() bool { return s.pictures.page.cancel == nil })
	s.loadImages(true)
	waitForGUI(t, func() bool { return get("other") != nil })
	if calls.Load() != 1 {
		t.Fatal("only the explicit image load should contact a remote host")
	}
	s.clearImages()
	if len(thumbs.entries) != 0 || drewThumbnail() {
		t.Fatal("clearing the cache did not remove thumbnails immediately")
	}
	waitForGUI(t, func() bool { return !s.pictures.clearing && thumbs.entries["cached"] != nil })
	if get("cached") != nil || get("other") != nil || calls.Load() != 1 {
		t.Fatal("cleared thumbnails reappeared or triggered a remote load")
	}
}
