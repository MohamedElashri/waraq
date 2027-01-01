package main

import (
	"testing"

	qt "github.com/mappu/miqt/qt6"
)

func checkReaderWordSelection(t *testing.T) {
	t.Helper()
	view := newReader(nil, func(*qt.QUrl) bool { return false })
	defer view.Delete()
	view.Resize(810, 680)
	view.Show()

	const body = `<p dir="rtl">بداية الفقرة عربية بالتمام.</p>
<p dir="rtl">كَتَبَ القَارِئُ ملاحظةً جديدة.</p>
<p dir="rtl"><span dir="ltr">Toolkit</span> يبدأ هذا المثال من هنا.</p>
<p dir="ltr"><span dir="rtl">أول</span> English receives Arabic text.</p>
<p>Browser likewise starts here.</p>`
	showArticle(view, &article{name: "Bilingual selection", html: body})
	qt.QCoreApplication_ProcessEvents()

	for _, sample := range []struct {
		word string
		edge bool
	}{
		{word: "Toolkit", edge: true},
		{word: "بداية"},
		{word: "الفقرة"},
		{word: "كَتَبَ"},
		{word: "أول"},
		{word: "English"},
		{word: "Browser"},
	} {
		cursor := view.Document().Find(sample.word)
		if cursor.IsNull() {
			releaseCursor(cursor)
			t.Fatalf("article is missing %q", sample.word)
		}
		end := view.CursorRect(cursor)
		cursor.SetPosition(cursor.SelectionStart())
		start := view.CursorRect(cursor)
		releaseCursor(cursor)

		x := (start.X() + end.X()) / 2
		if sample.edge {
			x = min(start.X(), end.X())
		}
		point := qt.NewQPointF3(float64(x), float64(start.Center().Y()))
		event := qt.NewQMouseEvent(qt.QEvent__MouseButtonDblClick, point, qt.LeftButton, qt.LeftButton, qt.NoModifier)
		qt.QCoreApplication_SendEvent(view.Viewport().QObject, event.QEvent)
		event.Delete()
		point.Delete()
		selected := view.TextCursor()
		got := withoutIsolates(selected.SelectedText())
		releaseCursor(selected)
		if got != sample.word {
			t.Errorf("double-clicking %q selected %q", sample.word, got)
		}
	}
}
