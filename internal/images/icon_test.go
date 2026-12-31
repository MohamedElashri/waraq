package images

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestDecodeIcon(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 160, 80))
	var jpg, pngData, gifData bytes.Buffer
	for _, err := range []error{jpeg.Encode(&jpg, src, nil), png.Encode(&pngData, src), gif.Encode(&gifData, src, nil)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, data := range [][]byte{jpg.Bytes(), pngData.Bytes(), gifData.Bytes()} {
		if got := DecodeIcon(data); got == nil || got.Rect != image.Rect(0, 0, 96, 48) {
			t.Fatal("expected a proportionally scaled icon")
		}
	}
	var large bytes.Buffer
	if err := png.Encode(&large, image.NewRGBA(image.Rect(0, 0, 513, 513))); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{nil, []byte("<svg/>"), large.Bytes(), append(pngData.Bytes(), make([]byte, 256<<10)...)} {
		if DecodeIcon(data) != nil {
			t.Fatal("accepted invalid or oversized icon")
		}
	}
}

func TestIconReduction(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 192, 96))
	src.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	src.SetRGBA(1, 0, color.RGBA{G: 128, A: 128})
	var data bytes.Buffer
	if err := png.Encode(&data, src); err != nil {
		t.Fatal(err)
	}
	got := DecodeIcon(data.Bytes())
	if got == nil || got.Rect != image.Rect(0, 0, 96, 48) ||
		got.RGBAAt(0, 0) != (color.RGBA{R: 64, G: 32, A: 96}) || got.RGBAAt(1, 0).A != 0 {
		t.Fatal("thumbnail lost color or transparency from a thin detail")
	}
}

func TestDecodeICO(t *testing.T) {
	le := binary.LittleEndian
	// A 2x2 bottom-up BGRA bitmap with a padded transparency mask.
	dib := make([]byte, 40+16+8)
	le.PutUint32(dib, 40)
	le.PutUint32(dib[4:], 2)
	le.PutUint32(dib[8:], 4)
	le.PutUint16(dib[12:], 1)
	le.PutUint16(dib[14:], 32)
	dib[40], dib[43], dib[50], dib[51] = 255, 255, 255, 128
	ico := make([]byte, 22)
	ico[2], ico[4], ico[6], ico[7] = 1, 1, 2, 2
	le.PutUint32(ico[14:], uint32(len(dib)))
	le.PutUint32(ico[18:], 22)
	ico = append(ico, dib...)
	got := DecodeIcon(ico)
	if got == nil || got.RGBAAt(0, 0) != (color.RGBA{R: 128, A: 128}) || got.RGBAAt(0, 1) != (color.RGBA{B: 255, A: 255}) {
		t.Fatal("incorrect bitmap orientation, channel order or alpha")
	}
	ico[22+43], ico[22+51], ico[22+56] = 0, 0, 0x80
	got = DecodeIcon(ico)
	if got == nil || got.RGBAAt(0, 0) != (color.RGBA{R: 255, A: 255}) || got.RGBAAt(0, 1).A != 0 {
		t.Fatal("incorrect AND mask")
	}
	for n := range len(ico) {
		if DecodeIcon(ico[:n]) != nil {
			t.Fatalf("accepted truncation at %d", n)
		}
	}
	for _, off := range []int{4, 6, 14, 18, 22, 26, 30, 36, 38} {
		bad := bytes.Clone(ico)
		le.PutUint32(bad[off:], 0xffffffff)
		if DecodeIcon(bad) != nil {
			t.Fatalf("accepted invalid field at %d", off)
		}
	}

	// ICO entries can use zero width and height bytes to mean 256x256.
	multi := make([]byte, 38)
	copy(multi, ico[:22])
	multi[4] = 2
	le.PutUint32(multi[18:], 38)
	var frame bytes.Buffer
	if err := png.Encode(&frame, image.NewRGBA(image.Rect(0, 0, 256, 256))); err != nil {
		t.Fatal(err)
	}
	le.PutUint32(multi[30:], uint32(frame.Len()))
	le.PutUint32(multi[34:], uint32(len(multi)+len(dib)))
	multi = append(multi, dib...)
	multi = append(multi, frame.Bytes()...)
	if got := DecodeIcon(multi); got == nil || got.Rect != image.Rect(0, 0, 96, 96) {
		t.Fatal("missing larger embedded PNG")
	}
}
