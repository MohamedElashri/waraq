package main

import (
	"container/list"
	"context"
	"image"
	"image/draw"
	"runtime"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"
	imagedraw "golang.org/x/image/draw"
	"golang.org/x/net/html"

	"waraq/internal/images"
	"waraq/internal/store"
)

const (
	thumbnailBatchSize = 8
	thumbnailCacheSize = 128
	thumbnailPixelSize = 144
)

type thumbnailKey struct {
	id, original, html, readerHTML string
}

type thumbnailEntry struct {
	key thumbnailKey
	img *qt.QImage
}

type timelineThumbnails struct {
	timer   *qt.QTimer
	session *session
	cancel  context.CancelFunc
	worker  chan struct{}
	pending []thumbnailKey
	entries map[string]*list.Element
	recent  list.List
}

func (s *shell) setupTimelineThumbnails() {
	t := &s.pictures.thumbnails
	t.worker = make(chan struct{}, 1)
	t.timer = qt.NewQTimer2(s.list.QObject)
	t.timer.SetSingleShot(true)
	t.timer.OnTimeout(s.loadTimelineThumbnails)
}

func (t *timelineThumbnails) stop() {
	t.timer.Stop()
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	t.pending = nil
}

func (s *shell) resetTimelineThumbnails() {
	t := &s.pictures.thumbnails
	t.stop()
	for _, entry := range t.entries {
		if img := entry.Value.(thumbnailEntry).img; img != nil {
			img.Delete()
		}
	}
	t.session = nil
	clear(t.entries)
	t.recent.Init()
}

func (s *shell) retryTimelineThumbnailMisses() {
	t := &s.pictures.thumbnails
	t.stop()
	for _, entry := range t.entries {
		if entry.Value.(thumbnailEntry).img == nil {
			t.remove(entry)
		}
	}
	s.list.Viewport().Update()
}

// Painting only consults memory and queues a small batch of visible articles.
func (s *shell) timelineThumbnail(a *article) *qt.QImage {
	c := s.session
	if s.timeline.HideThumbnails || s.pictures.clearing || s.db == nil || c == nil || c.ctx == nil || c.ctx.Err() != nil {
		return nil
	}
	t := &s.pictures.thumbnails
	if t.session != c {
		s.resetTimelineThumbnails()
		t.session = c
	}
	k := thumbnailKey{a.id, a.original, a.html, a.readerHTML}
	if entry := t.entries[k.id]; entry != nil {
		if value := entry.Value.(thumbnailEntry); value.key == k {
			t.recent.MoveToFront(entry)
			return value.img
		}
	}
	if t.cancel == nil && len(t.pending) < thumbnailBatchSize && !slices.Contains(t.pending, k) {
		if len(t.pending) == 0 {
			t.timer.Start(24)
		}
		t.pending = append(t.pending, k)
	}
	return nil
}

func (s *shell) loadTimelineThumbnails() {
	t, c, db := &s.pictures.thumbnails, s.session, s.db
	pending := t.pending
	t.pending = nil
	if len(pending) == 0 || c == nil || db == nil || t.session != c || s.pictures.clearing || s.timeline.HideThumbnails {
		return
	}
	ctx, cancel := context.WithCancel(c.ctx)
	t.cancel = cancel
	account, worker := c.account, t.worker
	background(ctx, func(ctx context.Context) ([]*image.RGBA, error) {
		// A raster decode can outlive cancellation. Hold off a subsequent
		// batch until the previous decoder has released its temporary pixels.
		select {
		case worker <- struct{}{}:
			defer func() { <-worker }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		result := make([]*image.RGBA, len(pending))
		for i, k := range pending {
			if ctx.Err() != nil {
				break
			}
			result[i] = cachedThumbnail(ctx, db, account, k)
		}
		return result, nil
	}, func(result []*image.RGBA, _ error) {
		cancel()
		t.cancel = nil
		for i, pic := range result {
			t.remember(pending[i], pic)
		}
		s.list.Viewport().Update()
	})
}

func (t *timelineThumbnails) remember(key thumbnailKey, pic *image.RGBA) {
	if t.entries == nil {
		t.entries = make(map[string]*list.Element)
	}
	if entry := t.entries[key.id]; entry != nil {
		t.remove(entry)
	}
	var img *qt.QImage
	if pic != nil {
		img = qtImage(pic)
		// The cache releases Qt images on the GUI thread at eviction.
		runtime.SetFinalizer(img, nil)
	}
	t.entries[key.id] = t.recent.PushFront(thumbnailEntry{key: key, img: img})
	if len(t.entries) > thumbnailCacheSize {
		t.remove(t.recent.Back())
	}
}

func (t *timelineThumbnails) remove(entry *list.Element) {
	value := t.recent.Remove(entry).(thumbnailEntry)
	if value.img != nil {
		value.img.Delete()
	}
	delete(t.entries, value.key.id)
}

func cachedThumbnail(ctx context.Context, db *store.DB, account int64, key thumbnailKey) *image.RGBA {
	for _, src := range thumbnailSources(key) {
		if ctx.Err() != nil {
			break
		}
		data, err := db.Image(ctx, account, src)
		if err != nil {
			continue
		}
		pic := images.Decode(data, 8_000_000)
		if pic == nil || min(pic.Bounds().Dx(), pic.Bounds().Dy()) < 72 {
			continue
		}
		// Crop around the center and keep only a small frame for HiDPI.
		bounds := pic.Bounds()
		side := min(bounds.Dx(), bounds.Dy())
		crop := image.Rect(0, 0, side, side).Add(bounds.Min.Add(image.Pt((bounds.Dx()-side)/2, (bounds.Dy()-side)/2)))
		size := min(side, thumbnailPixelSize)
		thumb := image.NewRGBA(image.Rect(0, 0, size, size))
		imagedraw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), pic, crop, draw.Src, nil)
		return thumb
	}
	return nil
}

func thumbnailSources(key thumbnailKey) []string {
	const maxSources, maxMarkup = 12, 512 << 10
	var sources []string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Namespace != "" {
				return
			}
			switch n.Data {
			case "head", "script", "style", "iframe", "object", "template":
				return
			case "img":
				for _, attr := range n.Attr {
					if attr.Key == "src" {
						raw := images.Source(attr.Val, key.original)
						if raw != "" && !slices.Contains(sources, raw) {
							sources = append(sources, raw)
						}
						break
					}
				}
				return
			}
		}
		for child := n.FirstChild; child != nil && len(sources) < maxSources; child = child.NextSibling {
			visit(child)
		}
	}
	for _, body := range []string{key.html, key.readerHTML} {
		if len(sources) == maxSources {
			break
		}
		if body == "" {
			continue
		}
		doc, err := html.Parse(strings.NewReader(body[:min(len(body), maxMarkup)]))
		if err == nil {
			visit(doc)
		}
	}
	return sources
}
