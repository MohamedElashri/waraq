package main

import (
	"fmt"
	"runtime"
	"strconv"

	qt "github.com/mappu/miqt/qt6"
)

type imageGallery struct {
	*qt.QDialog
	scroll          *qt.QScrollArea
	image, position *qt.QLabel
	actual          *qt.QPushButton
	previous, next  *qt.QPushButton
	frames          []*qt.QImage
	index           int
}

func (s *shell) enlargeImage(link *qt.QUrl) {
	if link.Scheme() != "waraq-image" || s.pictures.clearing {
		return
	}
	id, err := strconv.Atoi(link.Path())
	page := &s.pictures.page
	if err != nil || page.loaded[id] == nil {
		return
	}
	// URL indices follow the article. The gallery holds references to its
	// decoded images independently of the reader's document resources.
	var frames []*qt.QImage
	start := -1
	for i := range page.urls {
		if pic := page.loaded[i]; pic != nil {
			if i == id {
				start = len(frames)
			}
			frames = append(frames, pic)
		}
	}
	if start < 0 {
		return
	}
	s.closeImageGallery()
	gallery := newImageGallery(s.QWidget, frames, start)
	s.pictures.gallery = gallery
	gallery.OnDestroyed(func() {
		if s.pictures.gallery == gallery {
			s.pictures.gallery = nil
		}
	})
	fitWindow(gallery.QWidget, s.Width()*9/10, s.Height()*9/10)
	gallery.Open()
}

func (s *shell) closeImageGallery() {
	if gallery := s.pictures.gallery; gallery != nil {
		s.pictures.gallery = nil
		gallery.Reject()
	}
}

func newImageGallery(parent *qt.QWidget, frames []*qt.QImage, index int) *imageGallery {
	d := qt.NewQDialog(parent)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Article Image")
	g := &imageGallery{QDialog: d, frames: frames, index: index}
	layout := qt.NewQVBoxLayout(d.QWidget)
	g.scroll = qt.NewQScrollArea2()
	g.scroll.SetAlignment(qt.AlignCenter)
	g.image = qt.NewQLabel2()
	g.image.SetAccessibleName("Enlarged article image")
	g.scroll.SetWidget(g.image.QWidget)
	layout.AddWidget2(g.scroll.QWidget, 1)

	controls := qt.NewQHBoxLayout2()
	if len(frames) > 1 {
		previousKey, nextKey := "Left", "Right"
		if d.IsRightToLeft() {
			previousKey, nextKey = nextKey, previousKey
		}
		g.previous = g.navigationButton("Previous", previousKey, -1)
		g.next = g.navigationButton("Next", nextKey, 1)
		g.position = qt.NewQLabel2()
		g.position.SetAlignment(qt.AlignCenter)
		g.position.SetMinimumWidth(g.position.FontMetrics().HorizontalAdvance(fmt.Sprintf("%d of %d", len(frames), len(frames))))
		controls.AddWidget(g.previous.QWidget)
		controls.AddWidget(g.position.QWidget)
		controls.AddWidget(g.next.QWidget)
	}
	controls.AddStretch()
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Close)
	buttons.OnRejected(d.Reject)
	g.actual = buttons.AddButton2("Actual Size", qt.QDialogButtonBox__ActionRole)
	g.actual.SetAutoDefault(false)
	g.actual.SetCheckable(true)
	controls.AddWidget(buttons.QWidget)
	layout.AddLayout(controls.QLayout)

	g.actual.OnToggled(func(bool) { g.resizeImage() })
	g.scroll.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		if !g.actual.IsChecked() {
			g.resizeImage()
		}
	})
	g.showImage(index)
	return g
}

func (g *imageGallery) navigationButton(text, key string, step int) *qt.QPushButton {
	button := qt.NewQPushButton3(text)
	button.SetAutoDefault(false)
	button.SetToolTip(text + " image (" + key + ")")
	activate := func() { g.showImage(g.index + step) }
	button.OnClicked(activate)
	// Keep the arrows active when the scroll area or a scrollbar has focus.
	action := qt.NewQAction5(text+" image", g.QObject)
	shortcut(action, key)
	action.SetShortcutContext(qt.WidgetWithChildrenShortcut)
	action.OnTriggered(activate)
	g.AddAction(action)
	return button
}

func (g *imageGallery) showImage(index int) {
	if index < 0 || index >= len(g.frames) {
		return
	}
	g.index = index
	if g.position != nil {
		position := fmt.Sprintf("%d of %d", index+1, len(g.frames))
		g.position.SetText(position)
		g.image.SetAccessibleName("Enlarged article image " + position)
		g.previous.SetEnabled(index > 0)
		g.next.SetEnabled(index+1 < len(g.frames))
	}
	g.resizeImage()
	g.scroll.HorizontalScrollBar().SetValue(0)
	g.scroll.VerticalScrollBar().SetValue(0)
}

func (g *imageGallery) resizeImage() {
	img := g.frames[g.index]
	if !g.actual.IsChecked() {
		// In Fit mode the image should use the space made available by
		// removing the scrollbars from the preceding Actual Size view.
		limit := g.scroll.MaximumViewportSize()
		w, h := max(1, limit.Width()), max(1, limit.Height())
		if img.Width() > w || img.Height() > h {
			img = img.Scaled3(w, h, qt.KeepAspectRatio, qt.SmoothTransformation)
			runtime.SetFinalizer(img, nil)
			defer img.Delete()
		}
	}
	pixmap := qt.QPixmap_FromImage(img)
	runtime.SetFinalizer(pixmap, nil)
	defer pixmap.Delete()
	g.image.SetPixmap(pixmap)
	g.image.Resize(img.Width(), img.Height())
}
