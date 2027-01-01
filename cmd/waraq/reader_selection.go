package main

import (
	"runtime"
	"strings"
	"unicode"
	"unicode/utf16"

	qt "github.com/mappu/miqt/qt6"
)

func setReaderWordSelection(view *qt.QTextBrowser) {
	view.OnMouseDoubleClickEvent(func(super func(*qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() != qt.LeftButton || event.Modifiers() != qt.NoModifier ||
			view.TextInteractionFlags()&qt.TextSelectableByMouse == 0 {
			super(event)
			return
		}
		point := event.Position()
		runtime.SetFinalizer(point, nil)
		defer point.Delete()
		dx := readerDoubleClickAdjustment(view, point)
		if dx == 0 {
			super(event)
			return
		}

		// Let Qt update its wordwise drag state, selection and clipboard.
		point.SetX(point.X() + dx)
		global := event.GlobalPosition()
		runtime.SetFinalizer(global, nil)
		defer global.Delete()
		scene := event.ScenePosition()
		runtime.SetFinalizer(scene, nil)
		defer scene.Delete()
		adjusted := qt.NewQMouseEvent8(event.Type(), point, scene, global, event.Button(),
			event.Buttons(), event.Modifiers(), event.Source(), event.PointingDevice())
		defer adjusted.Delete()
		adjusted.SetTimestamp(event.Timestamp())
		adjusted.SetAccepted(event.IsAccepted())
		super(adjusted)
		event.SetAccepted(adjusted.IsAccepted())
	})
}

func readerDoubleClickAdjustment(view *qt.QTextBrowser, point *qt.QPointF) float64 {
	doc := view.Document()
	layout := doc.DocumentLayout()
	dx, dy := readerDocumentOffset(view)
	x := point.X() + dx
	probe := qt.NewQPointF3(x, point.Y()+dy)
	defer probe.Delete()
	exact := layout.HitTest(probe, qt.ExactHit)
	fuzzy := layout.HitTest(probe, qt.FuzzyHit)
	if exact < 0 || fuzzy < 0 || exact == fuzzy || layout.AnchorAt(probe) != "" {
		return 0
	}

	// At a bidi boundary the closest caret can belong to a different word
	// from the character under the pointer. An adjacent isolate can also
	// be the exact hit at the edge of a visible word.
	character := doc.CharacterAt(exact)
	runtime.SetFinalizer(character, nil)
	defer character.Delete()
	r := rune(character.Row())<<8 | rune(character.Cell())
	if !wordCharacter(r) && !unicode.IsMark(r) && !utf16.IsSurrogate(r) && !isIsolate(r) {
		return 0
	}
	cursor := qt.NewQTextCursor2(doc)
	defer releaseCursor(cursor)
	cursor.SetPosition(exact)
	cursor.Select(qt.QTextCursor__WordUnderCursor)
	start, end := cursor.SelectionStart(), cursor.SelectionEnd()
	sameWord := func(pos int) bool {
		if pos < start || pos > end {
			return false
		}
		cursor.SetPosition(pos)
		cursor.Select(qt.QTextCursor__WordUnderCursor)
		return cursor.SelectionStart() == start && cursor.SelectionEnd() == end
	}
	if !strings.ContainsFunc(cursor.SelectedText(), wordCharacter) || sameWord(fuzzy) {
		return 0
	}
	cursor.SetPosition(start)
	cursor.MovePosition2(qt.QTextCursor__StartOfBlock, qt.QTextCursor__KeepAnchor)
	if strings.ContainsFunc(cursor.SelectedText(), wordCharacter) {
		return 0
	}

	// A nearby caret inside this word keeps Qt's native triple-click
	// threshold intact. Never move a click onto a link.
	limit := float64(qt.QApplication_StartDragDistance())
	for step := 0.5; step < limit; step += 0.5 {
		for _, offset := range [...]float64{-step, step} {
			probe.SetX(x + offset)
			hit := layout.HitTest(probe, qt.ExactHit)
			if hit < start || hit >= end {
				continue
			}
			if sameWord(layout.HitTest(probe, qt.FuzzyHit)) && layout.AnchorAt(probe) == "" {
				return offset
			}
		}
	}
	return 0
}

func wordCharacter(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}
