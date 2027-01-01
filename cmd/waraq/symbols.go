package main

import (
	"runtime"
	"strings"

	qt "github.com/mappu/miqt/qt6"
)

// Some Linux installations lack Qt's SVG plugin. Render the fallback
// strokes in a 24-unit coordinate system, including a high DPI frame.
func (s *shell) symbol(name string) *qt.QIcon {
	if icon := s.symbols[name]; icon != nil {
		return icon
	}
	palette := s.Palette()
	defer runtime.KeepAlive(palette)
	color := palette.ColorWithCr(qt.QPalette__ButtonText)
	switch name {
	case "today", "starred":
		hue := 42
		if name == "today" {
			hue = 26
		}
		color = qt.QColor_FromHsv(hue, 228, 245)
	case "unread", "folder":
		color = palette.ColorWithCr(qt.QPalette__Highlight)
	}
	icon := qt.NewQIcon()
	icon.GoGC()
	system := qt.QIcon_FromTheme(name + "-symbolic")
	// Qt may silently return a full-color MIME or application icon for
	// a missing symbolic name. Tinting that would make a solid block.
	useTheme := system.Name() == name+"-symbolic" && name != "starred" && name != "folder"
	for _, size := range []int{16, 22, 32, 48, 64} {
		width := size
		if name == "list-add-menu" {
			width = size * 3 / 2
		}
		pix := qt.NewQPixmap2(width, size)
		clear := qt.NewQColor2(qt.Transparent)
		pix.FillWithFillColor(clear)
		clear.Delete()
		p := qt.NewQPainter2(pix.QPaintDevice)
		if themed := system.Pixmap2(size, size); useTheme && !themed.IsNull() {
			p.DrawPixmap11(0, 0, size, size, themed)
			p.SetCompositionMode(qt.QPainter__CompositionMode_SourceIn)
			p.FillRect5(0, 0, size, size, color)
		} else {
			scale := float64(size) / 24
			p.Scale(scale, scale)
			p.SetRenderHint(qt.QPainter__Antialiasing)
			pen := qt.NewQPen3(color)
			pen.SetWidthF(1.9)
			pen.SetCapStyle(qt.RoundCap)
			pen.SetJoinStyle(qt.RoundJoin)
			p.SetPenWithPen(pen)
			pen.Delete()
			if name == "starred" || name == "mail-unread" || name == "unread" {
				brush := qt.NewQBrush3(color)
				p.SetBrush(brush)
				brush.Delete()
			}
			drawSymbol(p, name)
		}
		p.End()
		p.Delete()
		icon.AddPixmap(pix)
		pix.Delete()
	}
	if s.symbols == nil {
		s.symbols = make(map[string]*qt.QIcon)
	}
	s.symbols[name] = icon
	return icon
}

func drawSymbol(p *qt.QPainter, name string) {
	path := func(points ...float64) {
		line := qt.NewQPainterPath()
		defer line.Delete()
		line.MoveTo2(points[0], points[1])
		for i := 2; i < len(points); i += 2 {
			line.LineTo2(points[i], points[i+1])
		}
		p.DrawPath(line)
	}
	switch name {
	case "list-add":
		path(3, 12, 21, 12)
		path(12, 3, 12, 21)
	case "list-add-menu":
		path(2, 12, 18, 12)
		path(10, 4, 10, 20)
		path(23, 10, 28, 15, 33, 10)
	case "document-open":
		path(11, 3, 5, 3, 5, 21, 19, 21, 19, 15)
		path(12, 12, 21, 3, 15, 3)
		path(21, 3, 21, 9)
	case "sidebar-show":
		p.DrawRoundedRect2(2, 4, 20, 16, 2, 2)
		path(9, 4, 9, 20)
	case "view-filter":
		path(3, 5, 21, 5, 14, 13, 14, 19, 10, 21, 10, 13, 3, 5)
	case "view-list-details":
		for _, y := range []int{5, 12, 19} {
			p.DrawLine2(3, y, 5, y)
			p.DrawLine2(9, y, 21, y)
		}
	case "application-menu":
		for _, y := range []int{5, 12, 19} {
			p.DrawLine2(3, y, 21, y)
		}
	case "view-refresh":
		p.DrawArc3(4, 4, 16, 16, 0, 290*16)
		path(15, 9, 21, 11, 22, 5)
	case "go-next-skip":
		p.DrawEllipse2(2, 2, 20, 20)
		path(8, 10, 12, 14, 16, 10)
	case "mail-read", "mail-unread":
		p.DrawEllipse2(4, 4, 16, 16)
	case "unread":
		p.DrawEllipse2(3, 3, 18, 18)
	case "starred", "non-starred":
		path(12, 2, 15, 9, 22, 10, 17, 15, 18, 22, 12, 18, 6, 22, 7, 15, 2, 10, 9, 9, 12, 2)
	case "later":
		path(6, 3, 18, 3, 18, 21, 12, 16, 6, 21, 6, 3)
	case "tag":
		path(3, 4, 12, 4, 21, 13, 13, 21, 3, 11, 3, 4)
		p.DrawEllipse2(6, 7, 2, 2)
	case "continue":
		p.DrawEllipse2(3, 3, 18, 18)
		path(12, 6, 12, 12, 16, 14)
	case "view-readermode":
		p.DrawRoundedRect2(4, 2, 16, 20, 2, 2)
		path(8, 7, 16, 7)
		path(8, 12, 16, 12)
		path(8, 17, 12, 17)
	case "internet-web-browser":
		p.DrawEllipse2(2, 2, 20, 20)
		path(16, 8, 14, 14, 8, 16, 10, 10, 16, 8)
	case "view-fullscreen":
		path(3, 9, 3, 3, 9, 3)
		path(15, 3, 21, 3, 21, 9)
		path(21, 15, 21, 21, 15, 21)
		path(9, 21, 3, 21, 3, 15)
	case "document-share":
		path(5, 10, 4, 10, 4, 21, 20, 21, 20, 10, 19, 10)
		path(7, 7, 12, 2, 17, 7)
		path(12, 2, 12, 15)
	case "image-x-generic":
		p.DrawRoundedRect2(2, 4, 20, 16, 2, 2)
		p.DrawEllipse2(6, 7, 4, 4)
		path(4, 19, 10, 13, 13, 16, 17, 12, 22, 17)
	case "edit-find":
		p.DrawEllipse2(3, 3, 14, 14)
		path(15, 15, 21, 21)
	case "folder":
		path(2, 5, 9, 5, 12, 8, 22, 8, 22, 20, 2, 20, 2, 5)
	case "today":
		p.DrawEllipse2(7, 7, 10, 10)
		for range 8 {
			path(12, 1, 12, 3)
			p.Translate2(12, 12)
			p.Rotate(45)
			p.Translate2(-12, -12)
		}
	}
}

func (s *shell) sidebarSymbols() {
	for _, f := range s.filters {
		key := f.key
		switch {
		case key == "all":
			key = "view-list-details"
		case strings.HasPrefix(key, "folder:"):
			key = "folder"
		case strings.HasPrefix(key, labelScopePrefix):
			key = "tag"
		case strings.HasPrefix(key, "feed:"):
			continue
		}
		f.node.SetIcon(0, s.symbol(key))
	}
}

func (s *shell) refreshSymbols() {
	s.sidebarSymbols()
	s.tools.menu.SetIcon(s.symbol("application-menu"))
	s.tools.options.SetIcon(s.symbol("view-list-details"))
	s.showLibraryAction.SetIcon(s.symbol("sidebar-show"))
	s.tools.compactNav.SetIcon(s.showLibraryAction.Icon())
	s.subscribe.DefaultAction().SetIcon(s.symbol("list-add"))
	s.searchIcon.SetIcon(s.symbol("edit-find"))
	s.unreadOnly.SetIcon(s.symbol("view-filter"))
	s.preview.DefaultAction().SetIcon(s.symbol("document-open"))
	s.nextUnread.DefaultAction().SetIcon(s.symbol("go-next-skip"))
	s.original.DefaultAction().SetIcon(s.symbol("internet-web-browser"))
	s.focusAction.SetIcon(s.symbol("view-fullscreen"))
	s.share.SetIcon(s.symbol("document-share"))
	s.pictures.load.SetIcon(s.symbol("image-x-generic"))
	s.syncButton.DefaultAction().SetIcon(s.symbol("view-refresh"))
	if s.session == nil {
		s.refresh.DefaultAction().SetIcon(s.symbol("view-refresh"))
	}
	if s.full.toggle.Text() == "Reader View" {
		s.full.toggle.SetIcon(s.symbol("view-readermode"))
	}
	s.updateFlagActions()
}
