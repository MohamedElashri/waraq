package images

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

// MaxIconSide allows 48 logical pixels on a 2x display.
const MaxIconSide = 96

// DecodeIcon handles bounded raster files and the common PNG and 32-bit
// entries in ICO containers. Only small thumbnails survive in the sidebar.
func DecodeIcon(data []byte) *image.RGBA {
	if len(data) == 0 || len(data) > 256<<10 {
		return nil
	}
	var pic *image.RGBA
	if len(data) >= 6 && bytes.HasPrefix(data, []byte{0, 0, 1, 0}) {
		pic = decodeICO(data)
	} else {
		pic = Decode(data, 512*512)
	}
	if pic == nil {
		return nil
	}
	w, h := pic.Rect.Dx(), pic.Rect.Dy()
	side := max(w, h)
	if side <= MaxIconSide {
		return pic
	}
	width := max(1, (w*MaxIconSide+side/2)/side)
	height := max(1, (h*MaxIconSide+side/2)/side)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	// Average premultiplied samples so thin lines and translucent edges
	// survive reduction. Each bounded source pixel contributes once.
	for y := range height {
		top, bottom := y*h/height, (y+1)*h/height
		for x := range width {
			left, right := x*w/width, (x+1)*w/width
			var r, g, b, a int
			for j := top; j < bottom; j++ {
				for i := left; i < right; i++ {
					c := pic.RGBAAt(i, j)
					r += int(c.R)
					g += int(c.G)
					b += int(c.B)
					a += int(c.A)
				}
			}
			n := (right - left) * (bottom - top)
			avg := func(sum int) uint8 { return uint8((sum + n/2) / n) }
			dst.SetRGBA(x, y, color.RGBA{R: avg(r), G: avg(g), B: avg(b), A: avg(a)})
		}
	}
	return dst
}

func decodeICO(data []byte) *image.RGBA {
	le := binary.LittleEndian
	count := int(le.Uint16(data[4:]))
	start := 6 + 16*count
	if count > 32 || start > len(data) {
		return nil
	}
	var best *image.RGBA
	area := 0
	for i := range count {
		entry := data[6+16*i:]
		// Directory dimensions are bytes, with zero representing 256.
		w, h := int(entry[0]-1)+1, int(entry[1]-1)+1
		n, offset := int(le.Uint32(entry[8:])), int(le.Uint32(entry[12:]))
		if w*h <= area || n <= 0 || offset < start || offset > len(data)-n {
			continue
		}
		frame := data[offset : offset+n]
		var pic *image.RGBA
		if bytes.HasPrefix(frame, []byte("\x89PNG\r\n\x1a\n")) {
			pic = Decode(frame, w*h)
		} else {
			pic = decodeIconDIB(frame, w, h)
		}
		if pic != nil && pic.Rect == image.Rect(0, 0, w, h) {
			best, area = pic, w*h
		}
	}
	return best
}

func decodeIconDIB(data []byte, w, h int) *image.RGBA {
	le := binary.LittleEndian
	// A BITMAPINFOHEADER includes both the color bitmap and the AND mask
	// in its height. Both are stored bottom-up.
	if len(data) < 40+4*w*h || le.Uint32(data) != 40 ||
		le.Uint32(data[4:]) != uint32(w) || le.Uint32(data[8:]) != uint32(2*h) ||
		le.Uint16(data[12:]) != 1 || le.Uint16(data[14:]) != 32 ||
		le.Uint32(data[16:]) != 0 || le.Uint32(data[32:]) != 0 {
		return nil
	}
	pixels, mask := data[40:40+4*w*h], data[40+4*w*h:]
	// Older files use a zero alpha channel and a separate, row-padded mask.
	alpha := false
	for i := 3; i < len(pixels); i += 4 {
		if pixels[i] != 0 {
			alpha = true
			break
		}
	}
	stride := ((w + 31) / 32) * 4
	if !alpha && len(mask) < stride*h {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			bgra := pixels[4*(y*w+x):]
			a := bgra[3]
			if !alpha && mask[y*stride+x/8]&(0x80>>(x%8)) == 0 {
				a = 255
			}
			dst.Set(x, h-1-y, color.NRGBA{R: bgra[2], G: bgra[1], B: bgra[0], A: a})
		}
	}
	return dst
}
