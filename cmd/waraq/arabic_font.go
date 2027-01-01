package main

import (
	"unicode"
	"unicode/utf16"

	qt "github.com/mappu/miqt/qt6"
)

// Apply the chosen family to Arabic runs without inserting characters or
// replacing existing formatting, so text selection and links keep their ranges.
func applyArabicReaderFont(doc *qt.QTextDocument, family string) {
	if family == "" {
		return
	}
	format := qt.NewQTextCharFormat()
	defer format.Delete()
	format.SetFontFamilies(append([]string{family}, doc.DefaultFont().Families()...))
	cursor := qt.NewQTextCursor2(doc)
	defer cursor.Delete()
	cursor.BeginEditBlock()
	defer cursor.EndEditBlock()

	for block := doc.Begin(); block.IsValid(); block = block.Next() {
		start, end, pos := -1, 0, block.Position()
		apply := func() {
			if start >= 0 {
				cursor.SetPosition(start)
				cursor.SetPosition2(end, qt.QTextCursor__KeepAnchor)
				cursor.MergeCharFormat(format)
				start = -1
			}
		}
		for _, character := range block.Text() {
			next := pos + utf16.RuneLen(character)
			switch {
			case unicode.Is(unicode.Arabic, character):
				if start < 0 {
					start = pos
				}
				end = next
			case start >= 0 && (unicode.IsMark(character) || character == '\u200c' || character == '\u200d'):
				end = next
			case unicode.IsSpace(character), unicode.IsPunct(character), isIsolate(character):
				// Neutral characters within a run can use the same family.
			default:
				apply()
			}
			pos = next
		}
		apply()
	}
}
