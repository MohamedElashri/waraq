package main

import (
	"runtime"
	"testing"

	qt "github.com/mappu/miqt/qt6"
)

func checkScrollbarDrag(t *testing.T) {
	bar := qt.NewQScrollBar3(qt.Vertical)
	defer bar.Delete()
	native := qt.QStyleFactory_Create("windows")
	native.SetParent(bar.QObject)
	bar.SetStyle(native)
	styleScrollBar(bar)
	bar.SetRange(0, 200)
	bar.SetPageStep(20)
	bar.Resize(bar.SizeHint().Width(), 300)
	bar.Show()

	option := qt.NewQStyleOptionSlider()
	defer option.Delete()
	option.InitFrom(bar.QWidget)
	option.SetOrientation(qt.Vertical)
	option.SetMinimum(bar.Minimum())
	option.SetMaximum(bar.Maximum())
	option.SetPageStep(bar.PageStep())
	thumb := bar.Style().SubControlRect(qt.QStyle__CC_ScrollBar, option.QStyleOptionComplex, qt.QStyle__SC_ScrollBarSlider, bar.QWidget)
	runtime.SetFinalizer(thumb, nil)
	defer thumb.Delete()
	x, y := thumb.Right()-1, thumb.Top()+thumb.Height()/2
	mouse := func(kind qt.QEvent__Type, x, y int, button, buttons qt.MouseButton) {
		point := qt.NewQPointF3(float64(x), float64(y))
		defer point.Delete()
		event := qt.NewQMouseEvent(kind, point, button, buttons, qt.NoModifier)
		defer event.Delete()
		qt.QCoreApplication_SendEvent(bar.QObject, event.QEvent)
	}

	mouse(qt.QEvent__MouseButtonPress, x, y, qt.LeftButton, qt.LeftButton)
	if !bar.IsSliderDown() {
		t.Fatal("thumb edge did not start a native drag")
	}
	mouse(qt.QEvent__MouseMove, x-120, y+120, qt.NoButton, qt.LeftButton)
	position := bar.Value()
	if position <= bar.Minimum() || position >= bar.Maximum() {
		t.Fatalf("moving off the track while dragging gave position %d", position)
	}
	mouse(qt.QEvent__MouseButtonRelease, x-120, y+120, qt.LeftButton, qt.NoButton)
	if bar.IsSliderDown() || bar.Value() != position {
		t.Fatalf("releasing outside the track did not retain position %d", position)
	}
}
