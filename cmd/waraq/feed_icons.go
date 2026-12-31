package main

import (
	"context"
	"image"
	"image/draw"
	"strings"
	"unicode"
	"unicode/utf8"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/images"
	"waraq/internal/reader"
)

// The document keeps just one local resource across redraws. Don't pass the
// subscription URL to Qt or count the feed icon as an article image.
func (s *shell) setHeaderIcon(icon *qt.QIcon) int {
	name := qt.NewQUrl3(reader.HeaderIcon)
	defer name.Delete()
	doc := s.view.Document()
	if icon == nil {
		empty := qt.NewQVariant()
		defer empty.Delete()
		doc.AddResource(int(qt.QTextDocument__ImageResource), name, empty)
		return 0
	}
	size := 2 * sourceHeight(s.view, s.appearance.FontSize)
	box := qt.NewQSize2(size, size)
	defer box.Delete()
	pix := icon.Pixmap3(box, s.view.DevicePixelRatioF())
	doc.AddResource(int(qt.QTextDocument__ImageResource), name, pix.ToQVariant())
	return size
}

// Keep the original small frame for the sidebar. Qt won't enlarge a
// QIcon for the timeline, so provide a smoothly scaled frame there too.
func publisherIcon(pic *image.RGBA, size int) *qt.QIcon {
	w, h := pic.Rect.Dx(), pic.Rect.Dy()
	if w != h {
		// The article header has a square slot. Center rectangular logos
		// on transparent padding instead of stretching them.
		side := max(w, h)
		square := image.NewRGBA(image.Rect(0, 0, side, side))
		draw.Draw(square, pic.Rect.Add(image.Pt((side-w)/2, (side-h)/2)), pic, pic.Rect.Min, draw.Src)
		pic = square
	}
	pix := qt.QPixmap_FromImage(qtImage(pic))
	icon := qt.NewQIcon2(pix)
	icon.GoGC()
	if pix.Width() < size {
		icon.AddPixmap(pix.Scaled3(size, size, qt.KeepAspectRatio, qt.SmoothTransformation))
	}
	return icon
}

// Use the subscription ID in all panes. Different feeds can have the same title.
func (s *shell) resetFeedIcons() {
	s.cancelFeedIcons()
	hadIcon := s.current != nil && s.loadedFeedIcons[s.current.feedID]
	s.loadedFeedIcons = make(map[string]bool)
	s.feedIcons = make(map[string]*qt.QIcon)
	s.refreshInitials()
	if hadIcon {
		s.redrawImages()
	}
}

// Changing the desktop palette or font only invalidates local artwork.
func (s *shell) refreshInitials() {
	empty := qt.NewQIcon()
	defer empty.Delete()
	size := 3 * s.tree.FontMetrics().Height()
	for _, f := range s.filters {
		id, ok := strings.CutPrefix(f.key, "feed:")
		if !ok || s.loadedFeedIcons[id] {
			continue
		}
		if s.timeline.HideIcons {
			f.node.SetIcon(0, empty)
			continue
		}
		icon := feedIcon(f.node.Text(0), id, s.tree.Font(), s.Palette(), size, s.tree.DevicePixelRatioF())
		s.feedIcons[id] = icon
		f.node.SetIcon(0, icon)
	}
}

// Use the first two words so feeds such as The Go Blog and The Qt Blog
// remain distinct even when FreshRSS has no icon for them.
func feedInitials(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(words) > 1 && strings.EqualFold(words[0], "the") {
		words = words[1:]
	}
	if len(words) == 0 {
		return "?"
	}
	var initials []rune
	for _, word := range words[:min(2, len(words))] {
		r, _ := utf8.DecodeRuneInString(word)
		initials = append(initials, unicode.ToUpper(r))
	}
	return string(initials)
}

func (s *shell) cancelFeedIcons() {
	if s.stopIcons != nil {
		s.stopIcons()
		s.stopIcons = nil
	}
}

func (s *shell) loadFeedIcons() {
	s.cancelFeedIcons()
	c, db := s.session, s.db
	if c == nil || db == nil || s.timeline.HideIcons || s.pictures.clearing {
		return
	}

	// Fetch each URL once, even when several feeds share a site.
	var urls []string
	ids := make(map[string][]string)
	for _, sub := range c.subs {
		if sub.IconURL == "" {
			continue
		}
		if ids[sub.IconURL] == nil {
			urls = append(urls, sub.IconURL)
		}
		ids[sub.IconURL] = append(ids[sub.IconURL], sub.ID)
	}
	if len(urls) == 0 {
		return
	}
	nodes := make(map[string]*qt.QTreeWidgetItem)
	for _, f := range s.filters {
		if id, ok := strings.CutPrefix(f.key, "feed:"); ok {
			nodes[id] = f.node
		}
	}
	ctx, cancel := context.WithCancel(c.ctx)
	s.stopIcons = cancel
	account, client, online := c.account, c.client, c.canLoadRemote()
	// Small sequential batches keep the UI responsive and limit server load.
	var next func()
	next = func() {
		if len(urls) == 0 {
			s.cancelFeedIcons()
			return
		}
		batch := urls[:min(8, len(urls))]
		urls = urls[len(batch):]
		background(ctx, func(ctx context.Context) (map[string]*image.RGBA, error) {
			result := make(map[string]*image.RGBA)
			for _, raw := range batch {
				if ctx.Err() != nil {
					break
				}
				// Keep icon bytes separate from article images even at identical URLs.
				key := "feed-icon:" + raw
				data, err := db.Image(ctx, account, key)
				if err != nil {
					continue
				}
				pic := images.DecodeIcon(data)
				if pic == nil && online {
					data, err = client.FeedIcon(ctx, raw)
					if err != nil {
						continue
					}
					pic = images.DecodeIcon(data)
					if pic != nil {
						_ = db.SaveImage(ctx, account, key, data)
					}
				}
				if pic != nil {
					result[raw] = pic
				}
			}
			return result, nil
		}, func(result map[string]*image.RGBA, _ error) {
			size := int(float64(3*s.list.FontMetrics().Height())*s.list.DevicePixelRatioF() + 0.5)
			for raw, pic := range result {
				icon := publisherIcon(pic, min(size, images.MaxIconSide))
				for _, id := range ids[raw] {
					if node := nodes[id]; node != nil {
						s.feedIcons[id] = icon
						s.loadedFeedIcons[id] = true
						node.SetIcon(0, icon)
						if s.current != nil && id == s.current.feedID {
							s.redrawImages()
						}
					}
				}
			}
			if len(result) > 0 {
				s.list.Viewport().Update()
			}
			next()
		})
	}
	next()
}
