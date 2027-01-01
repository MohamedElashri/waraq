package main

import (
	"runtime"

	qt "github.com/mappu/miqt/qt6"
)

func styleScrollBar(bar *qt.QScrollBar) {
	style := qt.NewQProxyStyle2(bar.Style().ObjectName())
	style.SetParent(bar.QObject)
	style.OnPixelMetric(func(base func(qt.QStyle__PixelMetric, *qt.QStyleOption, *qt.QWidget) int,
		metric qt.QStyle__PixelMetric, option *qt.QStyleOption, widget *qt.QWidget) int {
		switch metric {
		case qt.QStyle__PM_MaximumDragDistance:
			// Keep the native thumb grab when the pointer drifts off the track.
			return -1
		case qt.QStyle__PM_ScrollView_ScrollBarOverlap:
			return 0
		default:
			return base(metric, option, widget)
		}
	})
	style.OnStyleHint(func(base func(qt.QStyle__StyleHint, *qt.QStyleOption, *qt.QWidget, *qt.QStyleHintReturn) int,
		hint qt.QStyle__StyleHint, option *qt.QStyleOption, widget *qt.QWidget, result *qt.QStyleHintReturn) int {
		if hint == qt.QStyle__SH_ScrollBar_Transient {
			return 0
		}
		return base(hint, option, widget, result)
	})
	style.OnDrawComplexControl(func(base func(qt.QStyle__ComplexControl, *qt.QStyleOptionComplex, *qt.QPainter, *qt.QWidget),
		control qt.QStyle__ComplexControl, option *qt.QStyleOptionComplex, painter *qt.QPainter, widget *qt.QWidget) {
		base(control, option, painter, widget)
		if control != qt.QStyle__CC_ScrollBar || option.State()&qt.QStyle__State_Enabled == 0 {
			return
		}
		// Fill the native thumb, leaving its outline and hit rectangle intact.
		thumb := style.SubControlRect(control, option, qt.QStyle__SC_ScrollBarSlider, widget)
		runtime.SetFinalizer(thumb, nil)
		defer thumb.Delete()
		if thumb.IsEmpty() {
			return
		}
		inset := min(2, (min(thumb.Width(), thumb.Height())-1)/2)
		thumb.Adjust(inset, inset, -inset, -inset)
		palette := option.Palette()
		defer runtime.KeepAlive(palette)
		ink := palette.ColorWithCr(qt.QPalette__ButtonText)
		if option.ActiveSubControls()&qt.QStyle__SC_ScrollBarSlider != 0 && option.State()&qt.QStyle__State_Sunken != 0 {
			painter.FillRect6(thumb, ink)
		} else {
			surface := palette.ColorWithCr(qt.QPalette__Button)
			color := secondaryText(ink, surface)
			defer color.Delete()
			painter.FillRect6(thumb, color)
		}
	})
	bar.SetStyle(style.QStyle)
}
