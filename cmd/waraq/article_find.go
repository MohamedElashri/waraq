package main

import (
	"fmt"
	"runtime"
	"strings"
	"unicode/utf16"

	qt "github.com/mappu/miqt/qt6"
)

// MIQT attaches a Go finalizer to cursor values returned by Qt. Destroy
// them on the GUI thread because Qt unregisters them from the live document.
func releaseCursor(cursor *qt.QTextCursor) {
	runtime.SetFinalizer(cursor, nil)
	cursor.Delete()
}

type articleFind struct {
	bar            *qt.QWidget
	entry          *qt.QLineEdit
	count          *qt.QLabel
	previous, next *qt.QToolButton
	matches        []articleMatch
	index          int
}

func (s *shell) setupArticleFind(layout *qt.QVBoxLayout) {
	f := &s.find
	f.bar = qt.NewQWidget2()
	line := qt.NewQHBoxLayout(f.bar)
	unit := s.FontMetrics().Height()
	line.SetContentsMargins(unit/2, unit/4, unit/2, unit/4)
	line.SetSpacing(unit / 4)
	f.entry = qt.NewQLineEdit2()
	f.entry.SetAccessibleName("Find in article")
	f.entry.SetPlaceholderText("Find in article")
	f.entry.SetClearButtonEnabled(true)
	f.entry.SetMinimumHeight(2 * unit)
	f.entry.SetToolTip("Enter for next match, Shift+Enter for previous")
	line.AddWidget2(f.entry.QWidget, 1)
	f.count = qt.NewQLabel2()
	line.AddWidget(f.count.QWidget)
	button := func(name, tip, icon string, fallback qt.QStyle__StandardPixmap, click func()) *qt.QToolButton {
		b := tool(name, tip, s.icon(icon, fallback))
		b.SetAccessibleName(name)
		b.SetToolButtonStyle(qt.ToolButtonIconOnly)
		b.OnClicked(click)
		line.AddWidget(b.QWidget)
		return b
	}
	f.previous = button("Previous Match", "Previous match", "go-up", qt.QStyle__SP_ArrowUp, func() { s.findNext(true) })
	f.next = button("Next Match", "Next match", "go-down", qt.QStyle__SP_ArrowDown, func() { s.findNext(false) })
	f.previous.SetArrowType(qt.UpArrow)
	f.next.SetArrowType(qt.DownArrow)
	button("Close Find", "Close find (Escape)", "window-close", qt.QStyle__SP_TitleBarCloseButton, s.closeArticleFind)
	f.entry.OnTextChanged(func(string) {
		f.index = 0
		s.searchArticle()
	})
	f.entry.OnKeyPressEvent(func(super func(*qt.QKeyEvent), e *qt.QKeyEvent) {
		if e.Key() == int(qt.Key_Return) || e.Key() == int(qt.Key_Enter) {
			s.findNext(e.Modifiers()&qt.ShiftModifier != 0)
			return
		}
		super(e)
	})
	layout.AddWidget(f.bar)
	f.bar.Hide()
}

func (s *shell) updateArticleFindShortcutTips() {
	s.find.previous.SetToolTip("Previous match" + shortcutHint(s.findBackward))
	s.find.next.SetToolTip("Next match" + shortcutHint(s.findForward))
}

func (s *shell) openArticleFind() {
	if s.current == nil {
		return
	}
	s.showCompactPage(compactReader)
	f := &s.find
	if f.bar.IsHidden() {
		f.bar.Show()
		s.searchArticle()
	}
	f.entry.SetFocus()
	f.entry.SelectAll()
}

func (s *shell) closeArticleFind() {
	f := &s.find
	if f.bar.IsHidden() {
		return
	}
	focus := qt.QApplication_FocusWidget()
	if focus != nil && f.bar.IsAncestorOf(focus) {
		s.view.SetFocus()
	}
	f.entry.Clear()
	f.bar.Hide()
	// Settle the viewport before recording or restoring reading positions.
	f.bar.ParentWidget().Layout().Activate()
}

func (s *shell) refreshArticleFind() {
	if s.find.bar.IsHidden() {
		return
	}
	scroll := s.view.VerticalScrollBar()
	position := scroll.Value()
	s.searchArticle()
	scroll.SetValue(position)
}

// QTextCursor positions count UTF-16 code units, not bytes or runes.
func cursorLength(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}

type articleMatch struct{ start, end int }

func isIsolate(r rune) bool {
	return r >= '\u2066' && r <= '\u2069'
}

func withoutIsolates(text string) string {
	return strings.Map(func(r rune) rune {
		if isIsolate(r) {
			return -1
		}
		return r
	}, text)
}

// Ignore directional isolates when finding a phrase, then include any
// internal controls and trailing vowel marks in the Qt selection.
func findMatches(text, query string) []articleMatch {
	if query == "" {
		return nil
	}
	type omitted struct {
		pos  int
		mark bool
	}
	var controls []omitted
	pos := 0
	text = strings.Map(func(r rune) rune {
		if isIsolate(r) || vocalization(r) {
			controls = append(controls, omitted{pos, vocalization(r)})
			return -1
		}
		pos += utf16.RuneLen(r)
		return r
	}, strings.ToLower(text))

	var matches []articleMatch
	length := cursorLength(query)
	pos, hidden := 0, 0
	for {
		before, rest, found := strings.Cut(text, query)
		if !found {
			return matches
		}
		pos += cursorLength(before)
		for hidden < len(controls) && controls[hidden].pos <= pos {
			hidden++
		}
		start := pos + hidden
		pos += length
		for hidden < len(controls) && (controls[hidden].pos < pos || controls[hidden].pos == pos && controls[hidden].mark) {
			hidden++
		}
		matches = append(matches, articleMatch{start, pos + hidden})
		text = rest
	}
}

func (s *shell) searchArticle() {
	f := &s.find
	query := searchKey(f.entry.Text())
	f.matches = nil
	if query != "" {
		f.matches = findMatches(s.view.ToPlainText(), query)
	}
	f.next.SetEnabled(len(f.matches) > 0)
	f.previous.SetEnabled(len(f.matches) > 0)
	if len(f.matches) > 0 {
		f.index = min(f.index, len(f.matches)-1)
		s.showArticleMatch()
		return
	}
	f.count.SetText("")
	if query != "" {
		f.count.SetText("No matches")
	}
	cursor := s.view.TextCursor()
	defer releaseCursor(cursor)
	if cursor.HasSelection() {
		scroll := s.view.VerticalScrollBar()
		position := scroll.Value()
		cursor.ClearSelection()
		s.view.SetTextCursor(cursor)
		scroll.SetValue(position)
	}
}

func (s *shell) findNext(backward bool) {
	f := &s.find
	if f.bar.IsHidden() {
		s.openArticleFind()
		return
	}
	n := len(f.matches)
	if n == 0 {
		return
	}
	delta := 1
	if backward {
		delta = -1
	}
	f.index = (f.index + delta + n) % n
	s.showArticleMatch()
}

func (s *shell) showArticleMatch() {
	f := &s.find
	match := f.matches[f.index]
	cursor := s.view.TextCursor()
	defer releaseCursor(cursor)
	cursor.SetPosition(match.start)
	cursor.SetPosition2(match.end, qt.QTextCursor__KeepAnchor)
	s.view.SetTextCursor(cursor)
	s.view.EnsureCursorVisible()
	f.count.SetText(fmt.Sprintf("%d of %d", f.index+1, len(f.matches)))
}
