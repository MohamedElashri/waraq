package main

import (
	"math"

	qt "github.com/mappu/miqt/qt6"
)

// Blend secondary labels toward their own background. Keep the system ink
// when even a small reduction would take normal text below 4.5:1.
func secondaryText(foreground, background *qt.QColor) *qt.QColor {
	fr, fg, fb := foreground.Red(), foreground.Green(), foreground.Blue()
	br, bg, bb := background.Red(), background.Green(), background.Blue()
	base := luminance(br, bg, bb)
	for _, weight := range []int{60, 70, 80, 90} {
		mix := func(f, b int) int { return (weight*f + (100-weight)*b) / 100 }
		r, g, b := mix(fr, br), mix(fg, bg), mix(fb, bb)
		ink := luminance(r, g, b)
		if (max(base, ink) + 0.05) >= 4.5*(min(base, ink)+0.05) {
			return qt.NewQColor3(r, g, b)
		}
	}
	return qt.NewQColor3(fr, fg, fb)
}

func luminance(r, g, b int) float64 {
	linear := func(v int) float64 {
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}
