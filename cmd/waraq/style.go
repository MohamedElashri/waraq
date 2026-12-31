package main

import (
	"fmt"
	"hash/crc32"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/reader"
)

func (s *shell) rowHeight() int {
	headline := rowHeadline(s.list.Font())
	defer headline.Delete()
	fm := qt.NewQFontMetrics(headline)
	defer fm.Delete()
	return s.rowLineCount()*fm.Height() + 2*s.rowPadding()
}

func (s *shell) rowLineCount() int {
	lines := 2 + s.timeline.Excerpts
	if s.workspace.Layout == stacked {
		lines-- // Source and time share the headline row.
	}
	return lines
}

func (s *shell) rowPadding() int {
	line := s.list.FontMetrics().Height()
	switch s.timeline.Density {
	case "Compact":
		return line / 4
	case "Spacious":
		return line * 3 / 4
	default:
		return line / 2
	}
}

// Bound the text Qt has to shape before eliding a single line of a long article.
func rowText(text string) string {
	const limit = 1024
	if len(text) <= limit {
		return text
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	// If the cut lands inside a vocalized letter, omit the whole cluster.
	for end > 0 {
		r, _ := utf8.DecodeRuneInString(text[end:])
		if !unicode.IsMark(r) {
			break
		}
		_, size := utf8.DecodeLastRuneInString(text[:end])
		end -= size
	}
	return text[:end] + "\u2026"
}

// Choose the base direction before wrapping. A continuation that starts
// with a Latin name or a number still belongs to the same paragraph.
func rowTextFlags(text string) int {
	flags := int(qt.AlignAbsolute|qt.AlignVCenter) | int(qt.TextSingleLine)
	if reader.IsRTL(text) {
		return flags | int(qt.AlignRight) | int(qt.TextForceRightToLeft)
	}
	return flags | int(qt.AlignLeft) | int(qt.TextForceLeftToRight)
}

// A local monogram gives each feed an identity without contacting its site.
func feedIcon(name, id string, font *qt.QFont, palette *qt.QPalette, size int, scale float64) *qt.QIcon {
	defer runtime.KeepAlive(palette)
	initial := feedInitials(name)
	extent := int(float64(size)*scale + 0.5)
	pix := qt.NewQPixmap2(extent, extent)
	defer pix.Delete()
	pix.SetDevicePixelRatio(scale)
	clear := qt.NewQColor2(qt.Transparent)
	defer clear.Delete()
	pix.FillWithFillColor(clear)
	p := qt.NewQPainter2(pix.QPaintDevice)
	defer p.Delete()
	p.SetRenderHint(qt.QPainter__Antialiasing)
	p.SetPenWithStyle(qt.NoPen)
	p.SetBrush(palette.Base())
	radius := float64(size) / 6
	p.DrawRoundedRect2(0, 0, size, size, radius, radius)
	accent := palette.ColorWithCr(qt.QPalette__Highlight)
	// FreshRSS IDs often differ only in their final digit. Spread those
	// across the hue range, keeping a feed's color even if it's renamed.
	hue := int(uint64(crc32.ChecksumIEEE([]byte(id))) * 360 >> 32)
	tint := qt.QColor_FromHsv(hue, accent.Saturation(), accent.Value())
	brush := qt.NewQBrush3(tint)
	defer brush.Delete()
	p.SetBrush(brush)
	p.SetOpacity(0.30)
	p.DrawRoundedRect2(0, 0, size, size, radius, radius)
	p.SetOpacity(1)
	face := qt.NewQFont5(font)
	defer face.Delete()
	face.SetBold(true)
	face.SetPixelSize(size * 3 / 5)
	if utf8.RuneCountInString(initial) > 1 {
		face.SetPixelSize(size * 2 / 5)
	}
	p.SetFont(face)
	p.SetPen(palette.ColorWithCr(qt.QPalette__Text))
	p.DrawText7(0, 0, size, size, int(qt.AlignCenter), initial)
	p.End()
	icon := qt.NewQIcon2(pix)
	icon.GoGC()
	return icon
}

// Reserve a headline's full line height even for smaller captions so a
// wrapped headline can take the place of an excerpt without moving a row.
func rowFont(font *qt.QFont, percent int) *qt.QFont {
	face := qt.NewQFont5(font)
	if pt := font.PointSizeF(); pt > 0 {
		face.SetPointSizeF(pt * float64(percent) / 100)
	} else if px := font.PixelSize(); px > 0 {
		face.SetPixelSize(max(1, (px*percent+50)/100))
	}
	return face
}

func rowHeadline(font *qt.QFont) *qt.QFont {
	face := rowFont(font, 106)
	face.SetWeight(max(font.Weight(), qt.QFont__ExtraBold))
	return face
}

func rowCaption(font *qt.QFont) *qt.QFont {
	return rowFont(font, 92)
}

func (s *shell) styleRows() {
	delegate := qt.NewQStyledItemDelegate2(s.list.QObject)
	s.list.SetItemDelegate(delegate.QAbstractItemDelegate)
	delegate.OnPaint(func(_ func(*qt.QPainter, *qt.QStyleOptionViewItem, *qt.QModelIndex), p *qt.QPainter, opt *qt.QStyleOptionViewItem, index *qt.QModelIndex) {
		row := index.Row()
		if row < 0 || row >= len(s.items) {
			return
		}
		a := &s.items[row]
		r := opt.Rect()
		p.Save()
		defer p.Restore()
		p.SetClipRectWithQRect(r)

		font := opt.Font()
		titleFont := rowHeadline(font)
		defer titleFont.Delete()
		p.SetFont(titleFont)
		line := p.FontMetrics().Height()
		pad := s.rowPadding()
		gutter, gap := line/2, max(1, pad/8)
		r.Adjust(gutter, 0, -gutter, 0)

		state := opt.State()
		group := qt.QPalette__Active
		if state&qt.QStyle__State_Enabled == 0 {
			group = qt.QPalette__Disabled
		} else if state&qt.QStyle__State_Active == 0 || !s.list.HasFocus() {
			group = qt.QPalette__Inactive
		}
		role, background := qt.QPalette__Text, qt.QPalette__Base
		selected := state&qt.QStyle__State_Selected != 0
		if selected {
			role, background = qt.QPalette__HighlightedText, qt.QPalette__Highlight
		}
		palette := opt.Palette()
		defer runtime.KeepAlive(palette) // Color returns a reference into the palette.
		// Some styles reuse the active highlight even in an unfocused list.
		if selected && group == qt.QPalette__Inactive &&
			palette.Color(group, background).Rgba() == palette.Color(qt.QPalette__Active, background).Rgba() {
			role, background = qt.QPalette__WindowText, qt.QPalette__Midlight
		}
		primary := palette.Color(group, role)
		secondary := primary
		if group != qt.QPalette__Disabled {
			secondary = secondaryText(primary, palette.Color(group, background))
			defer secondary.Delete()
		}

		// Inset only the paint, not the hit area. A thin inner focus ring
		// identifies the keyboard cursor even within a multi-selection.
		p.Save()
		p.SetRenderHint(qt.QPainter__Antialiasing)
		radius := float64(line) / 3
		if selected || state&qt.QStyle__State_MouseOver != 0 && group != qt.QPalette__Disabled {
			p.SetPenWithStyle(qt.NoPen)
			if selected {
				p.SetBrush(palette.Brush(group, background))
			} else {
				p.SetBrush(palette.Brush(group, qt.QPalette__Highlight))
				p.SetOpacity(0.1)
			}
			p.DrawRoundedRect3(r.Adjusted(0, gap, 0, -gap), radius, radius)
		}
		if state&qt.QStyle__State_HasFocus != 0 {
			p.SetOpacity(1)
			p.SetPen(primary)
			p.SetBrushWithStyle(qt.NoBrush)
			p.DrawRoundedRect3(r.Adjusted(2, gap+2, -2, -gap-2), radius, radius)
		}
		p.Restore()
		x, y := r.X()+line, r.Y()+pad
		title, source := rowText(a.name), rowText(a.feed)
		var preview string
		if s.timeline.Excerpts > 0 {
			preview = rowText(reader.Preview(a.text, a.feed, a.name, a.author, a.published))
		}
		// Give combining marks room between baselines by sharing the outer
		// padding. Row heights stay uniform even with taller fallback fonts.
		pitch := line
		if strings.ContainsFunc(title, unicode.IsMark) || strings.ContainsFunc(preview, unicode.IsMark) ||
			strings.ContainsFunc(source, unicode.IsMark) {
			lines := s.rowLineCount()
			extra := max(0, pad-gap-2) / (lines + 1)
			pitch += extra
			// Leave room above the headline for the inset focus ring.
			y = r.Y() + max(gap+2+line/5, pad-(lines-1)*extra/2)
		}
		if !a.read {
			p.Save()
			p.SetRenderHint(qt.QPainter__Antialiasing)
			p.SetPenWithStyle(qt.NoPen)
			p.SetBrush(palette.Brush(group, qt.QPalette__Highlight))
			if role == qt.QPalette__HighlightedText {
				p.SetBrush(palette.Brush(group, role))
			}
			dot := max(4, line/2)
			p.DrawEllipse2(x-(line+dot)/2, y+(line-dot)/2, dot, dot)
			p.Restore()
		}
		id := a.feedID
		if id == "" {
			id = a.feed
		}
		if icon := s.feedIcons[id]; icon != nil {
			size := min(s.list.FontMetrics().Height()*3, r.Width()/7, r.Height()-2*pad)
			p.Save()
			if a.read && !selected {
				p.SetOpacity(0.65)
			}
			icon.Paint2(p, x, r.Y()+(r.Height()-size)/2, size, size)
			p.Restore()
			x += size + line/2
		}
		width := r.Width() - (x - r.X()) - line*3/4
		draw := func(text string, left, top, w, flags int) {
			if w <= 0 {
				return
			}
			if flags&int(qt.TextForceRightToLeft) != 0 {
				text = reader.IsolateRanges(text)
			}
			// Keep the horizontal clip, but let the row clip tall glyphs
			// instead of cutting vowel marks at the desktop font's line box.
			p.DrawText7(left, top-line, w, 3*line, flags, p.FontMetrics().ElidedText(text, qt.ElideRight, w))
		}
		when := a.published.Local().Format("2 Jan")
		if sameDay(a.published, s.day) {
			when = a.published.Local().Format("15:04")
		}
		if pos, _ := s.progress(a); pos.Max > 0 {
			when = fmt.Sprintf("%d%%  %s", min(99, max(1, pos.Scroll*100/pos.Max)), when)
		}
		if a.starred {
			when = "\u2605 " + when
		}
		meta := rowCaption(font)
		defer meta.Delete()
		meta.SetWeight(max(meta.Weight(), qt.QFont__DemiBold))
		p.SetPen(secondary)
		p.SetFont(meta)
		stamp := min(width, p.FontMetrics().HorizontalAdvance(when)+2)
		metaY, sourceWidth := y+(1+s.timeline.Excerpts)*pitch, width-stamp-line/2
		if s.workspace.Layout == stacked {
			metaY, sourceWidth = y, min(10*line, width/4)
		}
		draw(when, x+width-stamp, metaY, stamp, rowTextFlags(when))
		draw(source, x, metaY, sourceWidth, rowTextFlags(source))
		if s.workspace.Layout == stacked {
			x += sourceWidth + line/2
			width -= sourceWidth + stamp + line
		}
		// Keep the same line metrics and preserve the theme's selection contrast.
		if a.read {
			titleFont.SetWeight(max(font.Weight(), qt.QFont__Medium))
			if !selected {
				primary = secondary
			}
		}
		p.SetPen(primary)
		p.SetFont(titleFont)
		// Long headlines can borrow up to two preview lines.
		remaining := 1 + s.timeline.Excerpts
		drawLines := func(text string) {
			flags := rowTextFlags(text)
			for _, part := range rowLines(p.FontMetrics(), text, width, remaining) {
				draw(part, x, y, width, flags)
				y += pitch
				remaining--
			}
		}
		drawLines(title)
		if remaining > 0 {
			meta.SetWeight(font.Weight())
			p.SetFont(meta)
			p.SetPen(secondary)
			drawLines(preview)
		}
	})
}

func rowLines(fm *qt.QFontMetrics, text string, width, limit int) []string {
	if limit <= 0 || width <= 0 {
		return nil
	}
	limit = min(3, limit)
	lines := make([]string, 0, limit)
	for len(lines)+1 < limit {
		first, rest := wrapRow(fm, text, width)
		if rest == "" {
			break
		}
		lines = append(lines, first)
		text = rest
	}
	return append(lines, text)
}

// Qt measures the first line using the current font and writing system.
// Prefer whole words and leave the final line to the normal elision pass.
func wrapRow(fm *qt.QFontMetrics, text string, width int) (string, string) {
	text = rowText(text)
	if fm.HorizontalAdvance(text) <= width {
		return text, ""
	}
	// Eliding cursive text can add a joiner before the ellipsis.
	prefix := strings.TrimRight(fm.ElidedText(text, qt.ElideRight, width), "\u200d\u2026")
	if prefix == "" || !strings.HasPrefix(text, prefix) {
		return text, ""
	}
	if i := strings.LastIndexByte(prefix, ' '); i > 0 {
		word, _, _ := strings.Cut(text[i+1:], " ")
		// Avoid breaking a name or identifier that fits on its own line.
		// For oversized words keep using the remaining horizontal space.
		if i > len(prefix)/2 || fm.HorizontalAdvance(word) <= width {
			prefix = prefix[:i]
		}
	} else if first, _, found := strings.Cut(text, " "); found && fm.HorizontalAdvance(first) <= width {
		// ElidedText reserved room for a mark a wrapped line won't draw.
		prefix = first
	}
	return strings.TrimSpace(prefix), strings.TrimSpace(text[len(prefix):])
}
