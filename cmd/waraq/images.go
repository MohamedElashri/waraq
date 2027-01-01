package main

import (
	"context"
	"image"
	"runtime"
	"slices"
	"strconv"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/images"
)

// Only the displayed article owns decoded images. Never pass a source URL
// through to Qt's resource loader or desktop services.
type imagePage struct {
	id, feed, base, html string
	urls                 []string
	loaded               map[int]*qt.QImage
	cancel               context.CancelFunc
	remote, failed       bool
}

func (p *imagePage) stop() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func (s *shell) resetImages() {
	p := &s.pictures.page
	p.stop()
	s.dropImageResources()
	*p = imagePage{}
}

func (s *shell) dropImageResources() {
	s.closeImageGallery()
	p := &s.pictures.page
	s.setHeaderIcon(nil)
	if len(p.loaded) > 0 {
		// QTextDocument retains explicitly added resources across SetHtml.
		empty := qt.NewQVariant()
		defer empty.Delete()
		for id := range p.loaded {
			s.setImageResource(id, empty)
		}
	}
	clear(p.loaded)
}

func (s *shell) setImageResource(id int, data *qt.QVariant) {
	name := qt.NewQUrl3("waraq-image:" + strconv.Itoa(id))
	defer name.Delete()
	s.view.Document().AddResource(int(qt.QTextDocument__ImageResource), name, data)
}

func (s *shell) render() {
	s.prepareReader()
	a := s.current
	s.updateArticleMedia(a)
	p := &s.pictures.page
	if a == nil {
		s.resetImages()
		s.view.Clear()
		s.imageActions()
		return
	}
	body := a.html
	if s.full.page.on {
		body = a.readerHTML
	}
	changed := p.id != a.id || p.html != body || p.feed != a.feedID || p.base != a.original
	if changed {
		s.resetImages()
		*p = imagePage{id: a.id, feed: a.feedID, base: a.original, html: body, loaded: make(map[int]*qt.QImage)}
	}
	s.drawArticle()
	s.restorePosition()
	if changed && len(p.urls) > 0 && s.session != nil && !s.pictures.clearing {
		c := s.session
		trusted := c.imageFeeds[p.feed] && c.canLoadRemote()
		s.loadImages(trusted)
	} else {
		s.imageActions()
	}
}

func (s *shell) drawArticle() {
	p := &s.pictures.page
	// Reserve space for the scrollbar that a tall image may introduce.
	width := max(1, s.view.Viewport().Width()-int(2*s.view.Document().DocumentMargin())-s.view.VerticalScrollBar().SizeHint().Width())
	// Pre-scale with smooth filtering. Qt otherwise uses nearest-neighbor
	// sampling for rich-text images. Retain the original for enlargement.
	for id, img := range p.loaded {
		physical := int(float64(width) * s.view.DevicePixelRatioF())
		if img.Width() > physical {
			img = img.ScaledToWidth2(physical, qt.SmoothTransformation)
		}
		s.setImageResource(id, img.ToQVariant())
	}
	article := *s.current
	article.html = p.html
	var icon *qt.QIcon
	if s.loadedFeedIcons[article.feedID] {
		icon = s.feedIcons[article.feedID]
	}
	renderArticle(s.view, &article, s.appearance, s.setHeaderIcon(icon), func(raw string) (int, int, int) {
		src := images.Source(raw, p.base)
		if src == "" {
			return 0, 0, 0
		}
		id := slices.Index(p.urls, src)
		if id < 0 && len(p.urls) < 12 {
			id = len(p.urls)
			p.urls = append(p.urls, src)
		}
		if img := p.loaded[id]; img != nil {
			w := min(img.Width(), width)
			return id, w, max(1, img.Height()*w/img.Width())
		}
		return 0, 0, 0
	})
	s.refreshArticleFind()
}

func (s *shell) redrawImages() {
	if s.current == nil {
		return
	}
	bar := s.view.VerticalScrollBar()
	// Qt estimates the scroll range while laying out long documents. Measure
	// both layouts when scrolled, just as we do for saved reading positions.
	pos, total := bar.Value(), bar.Maximum()
	// Hold the visible text line steady when an image above it grows.
	// A replaced placeholder may change its own paragraph, in which
	// case the proportional offset remains the best available estimate.
	var paragraph string
	var number, within, top int
	if pos > 0 {
		total = s.articleRange()
		point := qt.NewQPoint2(0, s.view.FontMetrics().Height())
		defer point.Delete()
		anchor := s.view.CursorForPosition(point)
		defer releaseCursor(anchor)
		paragraph = anchor.Block().Text()
		number, within = anchor.BlockNumber(), anchor.PositionInBlock()
		top = s.view.CursorRect(anchor).Top()
	}
	cursor := s.view.TextCursor()
	defer releaseCursor(cursor)
	anchor, position := cursor.Anchor(), cursor.Position()
	selected := cursor.SelectedText()
	length := s.view.Document().CharacterCount()
	s.drawArticle()
	// A header icon adds or removes one object character before the story.
	// Inline images can replace alt text elsewhere, so verify the selection.
	// The find bar manages its own match during drawArticle.
	if selected != "" && s.find.bar.IsHidden() {
		shift := s.view.Document().CharacterCount() - length
		cursor.SetPosition(max(0, anchor+shift))
		cursor.SetPosition2(max(0, position+shift), qt.QTextCursor__KeepAnchor)
		if cursor.SelectedText() == selected {
			s.view.SetTextCursor(cursor)
		}
	}
	if total > 0 {
		if pos > 0 {
			pos = int(float64(pos)*float64(s.articleRange())/float64(total) + 0.5)
			block := s.view.Document().FindBlockByNumber(number)
			if paragraph != "" && block.IsValid() && block.Text() == paragraph {
				cursor.SetPosition(block.Position() + within)
				pos = bar.Value() + s.view.CursorRect(cursor).Top() - top
			}
		}
		bar.SetValue(pos)
	} else {
		s.restorePosition()
	}
}

// Qt copies from the pinned pixel buffer before it leaves this function.
func qtImage(pic *image.RGBA) *qt.QImage {
	var pin runtime.Pinner
	pin.Pin(&pic.Pix[0])
	defer pin.Unpin()
	tmp := qt.NewQImage6(&pic.Pix[0], pic.Bounds().Dx(), pic.Bounds().Dy(), int64(pic.Stride), qt.QImage__Format_RGBA8888_Premultiplied)
	defer tmp.Delete()
	return tmp.Copy()
}

func (s *shell) loadImages(remote bool) {
	p, c := &s.pictures.page, s.session
	if s.pictures.clearing || c == nil || len(p.urls) == 0 {
		return
	}
	p.stop()
	ctx, cancel := context.WithCancel(c.ctx)
	p.cancel, p.remote, p.failed = cancel, remote, false
	s.imageActions()
	remaining := 16_000_000
	urls := slices.Clone(p.urls)
	for id, img := range p.loaded {
		remaining -= img.Width() * img.Height()
		urls[id] = ""
	}
	db, account, fetch := s.db, c.account, s.pictures.fetch
	type loadedImages struct {
		pictures map[int]*image.RGBA
		saved    bool
	}
	backgroundTask(c.ctx, func(_ context.Context) (loadedImages, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		result := loadedImages{pictures: make(map[int]*image.RGBA)}
		var cacheErr error
		for id, src := range urls {
			if ctx.Err() != nil || remaining <= 0 {
				break
			}
			if src == "" {
				continue
			}
			data, err := db.Image(ctx, account, src)
			if err != nil {
				cacheErr = err
			}
			pic := images.Decode(data, remaining)
			if pic == nil && remote && ctx.Err() == nil {
				data, err = fetch(ctx, src)
				if err != nil {
					continue
				}
				pic = images.Decode(data, remaining)
				if pic != nil && ctx.Err() == nil {
					if err = db.SaveImage(ctx, account, src, data); err != nil {
						cacheErr = err
					} else {
						result.saved = true
					}
				}
			}
			if pic != nil {
				remaining -= pic.Bounds().Dx() * pic.Bounds().Dy()
				result.pictures[id] = pic
			}
		}
		return result, cacheErr
	}, func(result loadedImages, err error) {
		if result.saved && !s.pictures.clearing {
			s.retryTimelineThumbnailMisses()
		}
		// The saved cache is shared across articles, even after navigation.
		// Only the request for the current page can update its reader.
		if ctx.Err() != nil {
			return
		}
		p.stop()
		for id, pic := range result.pictures {
			p.loaded[id] = qtImage(pic)
		}
		p.failed = remote && len(p.loaded) < len(p.urls)
		s.imageActions()
		if len(result.pictures) > 0 {
			s.redrawImages()
		}
		if err != nil {
			s.StatusBar().ShowMessage2("Image cache unavailable. Check local storage.", 4000)
		}
	})
}
