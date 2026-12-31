package main

import (
	"context"
	"strconv"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/images"
)

type imageControls struct {
	page               imagePage
	button             *qt.QToolButton
	slot               *qt.QAction
	load, trust, clear *qt.QAction
	fetch              func(context.Context, string) ([]byte, error)
	clearing           bool
	stopClear          context.CancelFunc
}

func (s *shell) imageCommands() {
	u := &s.pictures
	u.fetch = images.Fetch
	button := s.actionTool("Load Images", "Contact image hosts for this article (Ctrl+I). They can see your IP address.", s.symbol("image-x-generic"), func() {
		if u.page.cancel != nil {
			u.page.stop()
			s.imageActions()
			return
		}
		s.loadImages(true)
	})
	u.load = button.DefaultAction()
	shortcut(u.load, "Ctrl+I")
	u.load.SetAutoRepeat(false)
	s.AddAction(u.load)
	u.trust = qt.NewQAction5("Always Load Images for This Feed", s.QObject)
	u.trust.SetCheckable(true)
	u.trust.OnTriggered(s.toggleImageFeed)
	u.clear = qt.NewQAction5("Clear Image Cache...", s.QObject)
	u.clear.OnTriggered(func() {
		s.confirmAction("Article Images", "Clear cached images for all accounts?", "Offline images and feed icons will be removed. Articles and feed permissions will stay in place.", "Clear Cache", s.clearImages)
	})
	options := qt.NewQMenu(button.QWidget)
	options.AddAction(u.trust)
	button.SetMenu(options)
	button.SetPopupMode(qt.QToolButton__MenuButtonPopup)
	u.button = button
}

func (s *shell) imageActions() {
	u, c := &s.pictures, s.session
	p := &u.page
	hasFeed := c != nil && p.feed != ""
	u.trust.SetEnabled(hasFeed && !u.clearing)
	u.trust.SetChecked(hasFeed && c.imageFeeds[p.feed])
	u.clear.SetEnabled(s.db != nil && !u.clearing)
	missing := len(p.urls) - len(p.loaded)
	// A local cache lookup should never flash a prompt over a saved image.
	active := c != nil && missing > 0 && !u.clearing && (p.cancel == nil || p.remote)
	action, tip := "Load Images", "Remote images blocked. Load for this article (Ctrl+I). Image hosts can see your IP address."
	switch {
	case p.cancel != nil && p.remote:
		action, tip = "Stop Loading Images", "Stop loading images (Ctrl+I)"
	case p.failed:
		action, tip = "Retry Images", "Some images unavailable. Retry (Ctrl+I). Image hosts can see your IP address."
	case u.trust.IsChecked():
		tip = "Images not cached. Load for this article (Ctrl+I). Image hosts can see your IP address."
	}
	changed := u.load.Text() != action || u.slot.IsVisible() != active
	u.load.SetText(action)
	if p.remote && p.cancel != nil {
		u.load.SetIconText("Stop")
	} else {
		u.load.SetIconText(action)
	}
	u.load.SetToolTip(tip)
	u.button.SetAccessibleName(action)
	u.button.SetAccessibleDescription(tip)
	u.load.SetEnabled(active)
	if changed {
		u.slot.SetVisible(active)
		s.fitToolbar()
	}
}

func (s *shell) confirmAction(caption, title, detail, action string, yes func()) {
	box := qt.NewQMessageBox6(qt.QMessageBox__Question, caption, "", qt.QMessageBox__Cancel, s.settingsParent())
	box.SetAttribute(qt.WA_DeleteOnClose)
	box.SetTextFormat(qt.PlainText)
	box.SetText(title)
	box.SetInformativeText(detail)
	box.AddButton2(action, qt.QMessageBox__AcceptRole).OnClicked(yes)
	box.SetDefaultButtonWithButton(qt.QMessageBox__Cancel)
	box.Open()
}

func (s *shell) toggleImageFeed() {
	c, p := s.session, &s.pictures.page
	feed := p.feed
	allow := !c.imageFeeds[feed]
	s.imageActions()
	apply := func() {
		if c != s.session || feed != p.feed {
			return
		}
		if err := s.db.SetImageFeed(c.account, feed, allow); err != nil {
			s.StatusBar().ShowMessage2("Could not save image permission. Check local storage.", 4000)
			return
		}
		if c.imageFeeds == nil {
			c.imageFeeds = make(map[string]bool)
		}
		c.imageFeeds[feed] = allow
		if !allow {
			p.stop()
		}
		s.imageActions()
		if allow && c.canLoadRemote() && len(p.loaded) < len(p.urls) {
			s.loadImages(true)
		}
	}
	if allow {
		s.confirmAction("Article Images", "Always load images for "+s.current.feed+"?", "While signed in, opening or previewing an article from this feed will contact its image hosts. They can see your IP address and track views.", "Always Load", apply)
	} else {
		apply()
	}
}

func (s *shell) clearImages() {
	u := &s.pictures
	u.clearing = true
	s.cancelFeedIcons()
	ctx, cancel := context.WithCancel(context.Background())
	u.stopClear = cancel
	u.page.stop()
	s.imageActions()
	db := s.db
	background(ctx, func(ctx context.Context) (bool, error) {
		return true, db.ClearImages(ctx)
	}, func(_ bool, err error) {
		cancel()
		u.clearing = false
		if err != nil {
			s.StatusBar().ShowMessage2("Could not clear the image cache. Check local storage.", 4000)
		} else {
			// Keep the current article and its eligible sources, without
			// starting another automatic fetch after a deliberate clear.
			s.resetFeedIcons()
			s.list.Viewport().Update()
			s.dropImageResources()
			u.page.failed = false
			s.redrawImages()
			s.StatusBar().ShowMessage2("Image cache cleared", 2000)
		}
		s.imageActions()
	})
}

func (s *shell) enlargeImage(link *qt.QUrl) {
	if link.Scheme() != "waraq-image" {
		return
	}
	id, err := strconv.Atoi(link.Path())
	pic := s.pictures.page.loaded[id]
	if err != nil || pic == nil {
		return
	}
	d := qt.NewQDialog(s.QWidget)
	d.SetAttribute(qt.WA_DeleteOnClose)
	d.SetWindowTitle("Article Image")
	layout := qt.NewQVBoxLayout(d.QWidget)
	scroll := qt.NewQScrollArea2()
	scroll.SetAlignment(qt.AlignCenter)
	label := qt.NewQLabel2()
	label.SetAccessibleName("Enlarged article image")
	scroll.SetWidget(label.QWidget)
	layout.AddWidget2(scroll.QWidget, 1)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Close)
	buttons.OnRejected(d.Reject)
	actual := buttons.AddButton2("Actual Size", qt.QDialogButtonBox__ActionRole)
	actual.SetCheckable(true)
	layout.AddWidget(buttons.QWidget)
	resize := func() {
		img := pic
		if !actual.IsChecked() {
			w, h := scroll.Viewport().Width(), scroll.Viewport().Height()
			if pic.Width() > w || pic.Height() > h {
				img = pic.Scaled3(w, h, qt.KeepAspectRatio, qt.SmoothTransformation)
			}
		}
		label.SetPixmap(qt.QPixmap_FromImage(img))
		label.Resize(img.Width(), img.Height())
	}
	actual.OnToggled(func(bool) { resize() })
	scroll.OnResizeEvent(func(super func(*qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		resize()
	})
	d.Resize(s.Width()*9/10, s.Height()*9/10)
	d.Open()
}
