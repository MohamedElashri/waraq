package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"path/filepath"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkImageGallery(t *testing.T) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	ctx := t.Context()
	const root = "https://example.org"
	lib, err := db.Import(ctx, root, "reader", nil, []store.Article{
		{ID: "photos", FeedID: "feed", Title: "Photos", URL: root + "/post", Published: 2,
			HTML: `<img src="/wide.png"><img src="/missing.png"><img src="/tall.png"><img src="/small.png">`},
		{ID: "plain", FeedID: "feed", Title: "Plain", HTML: "<p>Body</p>", Published: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct {
		path          string
		width, height int
	}{
		{"/wide.png", 1300, 930},
		{"/tall.png", 600, 1300},
		{"/small.png", 230, 140},
	} {
		var data bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, file.width, file.height))
		if err = png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		if err = db.SaveImage(ctx, lib.ID, root+file.path, data.Bytes()); err != nil {
			t.Fatal(err)
		}
	}

	var calls atomic.Int32
	s := newShell(nil, func(*qt.QUrl) bool {
		t.Error("internal gallery link reached the external opener")
		return false
	})
	defer s.Delete()
	s.db = db
	s.pictures.fetch = func(context.Context, string) ([]byte, error) {
		calls.Add(1)
		return nil, context.Canceled
	}
	s.showLibrary(lib)
	waitForGUI(t, func() bool { return s.pictures.page.cancel == nil })
	if len(s.pictures.page.loaded) != 3 || len(s.pictures.page.urls) != 4 {
		t.Fatal("expected three cached images and one missing source")
	}
	s.session.client = &freshrss.Client{}
	s.session.imageFeeds = map[string]bool{"feed": true}
	link := qt.NewQUrl3("waraq-image:2")
	defer link.Delete()
	s.view.AnchorClicked(link)
	events := qt.QCoreApplication_ProcessEvents
	events()
	gallery := s.pictures.gallery
	if gallery == nil || gallery.position.Text() != "2 of 3" || !gallery.previous.IsEnabled() || !gallery.next.IsEnabled() {
		t.Fatal("expected the clicked image to open between its neighboring cached images")
	}
	gallery.Resize(470, 440)
	events()
	fitWidth, fitHeight := gallery.image.Width(), gallery.image.Height()
	ratioError := fitWidth*1300 - fitHeight*600
	if fitHeight >= 1300 || ratioError >= 1300 || ratioError <= -1300 {
		t.Fatalf("fitting a portrait image distorted it: %dx%d", fitWidth, fitHeight)
	}
	gallery.actual.Click()
	events()
	if gallery.image.Width() != 600 || gallery.image.Height() != 1300 {
		t.Fatal("Actual Size did not show the source dimensions")
	}
	bar := gallery.scroll.VerticalScrollBar()
	bar.SetFocusPolicy(qt.StrongFocus)
	bar.SetFocus()
	bar.SetValue(30)
	events()
	if !bar.HasFocus() || !bar.IsVisible() {
		t.Fatal("expected keyboard focus on the image scrollbar")
	}
	arrow := func(key qt.Key) {
		t.Helper()
		event := qt.NewQKeyEvent3(qt.QEvent__KeyPress, int(key), qt.NoModifier, "")
		defer event.Delete()
		qt.QCoreApplication_SendEvent(bar.QObject, event.QEvent)
		events()
	}
	arrow(qt.Key_Left)
	if gallery.position.Text() != "1 of 3" || gallery.previous.IsEnabled() ||
		gallery.image.Width() != 1300 || gallery.image.Height() != 930 || bar.Value() != 0 {
		t.Fatal("Left should reach the first cached image at its source dimensions and reset panning")
	}
	arrow(qt.Key_Right)
	if gallery.position.Text() != "2 of 3" || !gallery.actual.IsChecked() || gallery.image.Width() != 600 {
		t.Fatal("Right should skip the missing image and keep Actual Size selected")
	}
	gallery.actual.Click()
	events()
	if gallery.image.Width() != fitWidth || gallery.image.Height() != fitHeight || bar.IsVisible() {
		t.Fatal("leaving Actual Size lost the original fit or left a scrollbar visible")
	}
	gallery.next.Click()
	if gallery.position.Text() != "3 of 3" || gallery.next.IsEnabled() ||
		gallery.image.Width() != 230 || gallery.image.Height() != 140 {
		t.Fatal("Next should stop at the last image without enlarging a small source")
	}
	settings := s.appearance
	settings.Theme = "Dark"
	s.applyAppearance(settings)
	events()
	if s.pictures.gallery != gallery || gallery.position.Text() != "3 of 3" || calls.Load() != 0 {
		t.Fatal("changing the theme changed the open image or triggered a network load")
	}
	s.previewRow(1)
	if s.pictures.gallery != nil {
		t.Fatal("changing articles left the previous image gallery open")
	}

	delete(s.session.imageFeeds, "feed")
	s.previewRow(0)
	waitForGUI(t, func() bool { return s.pictures.page.cancel == nil })
	s.view.AnchorClicked(link)
	if s.pictures.gallery == nil {
		t.Fatal("could not reopen the cached image gallery")
	}
	s.clearImages()
	if s.pictures.gallery != nil {
		t.Fatal("clearing the cache should close the image gallery")
	}
	waitForGUI(t, func() bool { return !s.pictures.clearing })
	s.view.AnchorClicked(link)
	if s.pictures.gallery != nil || calls.Load() != 0 {
		t.Fatal("cleared gallery image reappeared or caused a network load")
	}
}
