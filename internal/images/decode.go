package images

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"strings"

	_ "golang.org/x/image/webp"
)

// Source resolves only against the article's original URL, never a feed's
// <base> tag, a file path or a FreshRSS endpoint. It performs no network I/O.
func Source(src, original string) string {
	src = strings.TrimSpace(src)
	if src == "" || len(src) > 8192 || strings.HasPrefix(src, "#") {
		return ""
	}
	u, err := url.Parse(src)
	if err != nil {
		return ""
	}
	if !u.IsAbs() {
		base, err := url.Parse(original)
		if err != nil || base.Scheme != "https" || base.User != nil || base.Hostname() == "" {
			return ""
		}
		u = base.ResolveReference(u)
	}
	u.Fragment, u.RawFragment = "", ""
	raw := u.String()
	if len(raw) > 8192 || !AllowedURL(raw) {
		return ""
	}
	return raw
}

// Decode checks the dimensions before allocating pixels. Only the first frame
// is used. Feed data never goes to a desktop image plugin.
func Decode(data []byte, remaining int) *image.RGBA {
	if len(data) == 0 || len(data) > MaxBytes {
		return nil
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (kind != "jpeg" && kind != "png" && kind != "gif" && kind != "webp") ||
		cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 ||
		cfg.Width*cfg.Height > min(remaining, 8_000_000) {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || src.Bounds().Empty() || src.Bounds().Dx() > cfg.Width || src.Bounds().Dy() > cfg.Height {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}
