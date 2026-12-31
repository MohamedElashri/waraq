package main

import (
	"fmt"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"
)

type shortcutBinding struct {
	id, label string
	action    *qt.QAction
	defaults  []string
	inArticle bool
}

func (s *shell) addShortcutBinding(id, label string, action *qt.QAction, aliases ...string) {
	key := action.Shortcut().ToStringWithFormat(qt.QKeySequence__PortableText)
	s.shortcutBindings = append(s.shortcutBindings, shortcutBinding{
		id: id, label: label, action: action, defaults: append([]string{key}, aliases...),
		inArticle: action.ShortcutContext() == qt.WidgetShortcut,
	})
}

func (s *shell) setupShortcutBindings() {
	s.addShortcutBinding("reader-view", "Toggle Reader View", s.full.toggle)
	s.addShortcutBinding("article-images", "Load or stop article images", s.pictures.load)
	slices.SortFunc(s.shortcutBindings, func(a, b shortcutBinding) int { return strings.Compare(a.label, b.label) })
	for _, binding := range s.shortcutBindings {
		binding.trackToolTip()
	}
	s.applyShortcuts(s.workspace.Shortcuts)
}

func shortcutHint(action *qt.QAction) string {
	if action != nil {
		if key := action.Shortcut().ToStringWithFormat(qt.QKeySequence__NativeText); key != "" {
			return " (" + key + ")"
		}
	}
	return ""
}

// Keep existing contextual wording such as "Mark Unread" as the action state changes.
func (b shortcutBinding) trackToolTip() {
	action := b.action
	defaultText := " (" + b.defaults[0] + ")"
	source, rendered := action.ToolTip(), action.ToolTip()
	action.OnChanged(func() {
		if current := action.ToolTip(); current != rendered {
			source = current
		}
		rendered = strings.ReplaceAll(source, defaultText, shortcutHint(action))
		if action.ToolTip() != rendered {
			action.SetToolTip(rendered)
		}
	})
}

func (b shortcutBinding) keys(overrides map[string]string) []string {
	if key, overridden := overrides[b.id]; overridden {
		if key == "" {
			return nil
		}
		return []string{key}
	}
	return b.defaults
}

func (s *shell) applyShortcuts(overrides map[string]string) {
	overrides, _ = s.validateShortcuts(overrides)
	for _, binding := range s.shortcutBindings {
		keys := binding.keys(overrides)
		sequences := make([]qt.QKeySequence, 0, len(keys))
		for _, key := range keys {
			sequence := qt.NewQKeySequence7(key, qt.QKeySequence__PortableText)
			defer sequence.Delete()
			sequences = append(sequences, *sequence)
		}
		binding.action.SetShortcuts(sequences)
	}
	s.updateArticleFindShortcutTips()
	if len(s.filters) != 0 {
		s.searchScope()
	}
}

var reservedShortcuts = []string{
	// Fixed application bindings.
	"Alt+Down", "Ctrl+,", "Ctrl+Q", "Ctrl+Z", "F1", "F10", "Shift+F10",
	// Text editing, system and native widget navigation.
	"Alt+F4", "Backspace", "Ctrl+A", "Ctrl+C", "Ctrl+V", "Ctrl+X", "Ctrl+Y", "Ctrl+Shift+Z",
	"Ctrl+Backspace", "Ctrl+Delete", "Ctrl+Left", "Ctrl+Right", "Ctrl+Home", "Ctrl+End",
	"Ctrl+Shift+Left", "Ctrl+Shift+Right", "Ctrl+Shift+Home", "Ctrl+Shift+End",
	"Ctrl+Insert", "Shift+Insert", "Shift+Delete",
	"Delete", "End", "Enter", "Escape", "Home", "Insert", "Return", "Tab", "Shift+Tab",
	"Left", "Right", "Up", "Down", "PgUp", "PgDown", "Shift+Left", "Shift+Right", "Shift+Up", "Shift+Down",
	"Shift+Home", "Shift+End", "Shift+PgUp", "Shift+PgDown",
}

func (s *shell) validateShortcuts(draft map[string]string) (map[string]string, string) {
	if len(draft) == 0 {
		return nil, ""
	}
	type assignedShortcut struct {
		sequence *qt.QKeySequence
		label    string
	}
	assigned := make([]assignedShortcut, 0, len(reservedShortcuts)+len(s.shortcutBindings))
	for _, key := range reservedShortcuts {
		sequence := qt.NewQKeySequence7(key, qt.QKeySequence__PortableText)
		defer sequence.Delete()
		assigned = append(assigned, assignedShortcut{sequence, ""})
	}
	overrides := make(map[string]string)
	for _, binding := range s.shortcutBindings {
		key, edited := draft[binding.id]
		if edited && key == "" {
			overrides[binding.id] = ""
			continue
		}
		keys := binding.defaults
		if edited {
			sequence := qt.NewQKeySequence7(key, qt.QKeySequence__PortableText)
			defer sequence.Delete()
			if sequence.IsEmpty() || sequence.Count() == 0 {
				return nil, fmt.Sprintf("Enter a valid shortcut for %s.", binding.label)
			}
			for i := 0; i < sequence.Count(); i++ {
				stroke := sequence.OperatorSubscript(uint(i))
				if stroke.Key() == qt.Key_unknown {
					return nil, fmt.Sprintf("Enter a valid shortcut for %s.", binding.label)
				}
			}
			first := sequence.OperatorSubscript(0)
			if !binding.inArticle &&
				first.KeyboardModifiers()&(qt.ControlModifier|qt.AltModifier|qt.MetaModifier) == 0 &&
				(first.Key() < qt.Key_F1 || first.Key() > qt.Key_F35) {
				return nil, fmt.Sprintf("Use Ctrl, Alt, Meta or a function key for %s.", binding.label)
			}
			key = sequence.ToStringWithFormat(qt.QKeySequence__PortableText)
			if key != binding.defaults[0] {
				overrides[binding.id] = key
				keys = []string{key}
			}
		}
		for _, key := range keys {
			sequence := qt.NewQKeySequence7(key, qt.QKeySequence__PortableText)
			defer sequence.Delete()
			for _, other := range assigned {
				if sequence.Matches(other.sequence) == qt.QKeySequence__NoMatch &&
					other.sequence.Matches(sequence) == qt.QKeySequence__NoMatch {
					continue
				}
				if other.label == "" {
					return nil, fmt.Sprintf("%s is reserved by Waraq or Qt.", sequence.ToStringWithFormat(qt.QKeySequence__NativeText))
				}
				return nil, fmt.Sprintf("The shortcuts for %s and %s conflict.", other.label, binding.label)
			}
			assigned = append(assigned, assignedShortcut{sequence, binding.label})
		}
	}
	if len(overrides) == 0 {
		return nil, ""
	}
	return overrides, ""
}

func (s *shell) shortcutSettings(page *qt.QVBoxLayout, unit int, changed func()) func() (map[string]string, string) {
	form := settingsForm(page, unit)
	editors := make([]*qt.QKeySequenceEdit, 0, len(s.shortcutBindings))
	hint := qt.NewQLabel3("Select a shortcut field and press the keys. Use the clear button to remove a shortcut.")
	hint.SetWordWrap(true)
	form.AddRowWithWidget(hint.QWidget)
	settingsButton(form, "", "Restore Default Shortcuts", func() {
		for i, binding := range s.shortcutBindings {
			sequence := qt.NewQKeySequence7(binding.defaults[0], qt.QKeySequence__PortableText)
			editors[i].SetKeySequence(sequence)
			sequence.Delete()
		}
		changed()
	})
	for _, binding := range s.shortcutBindings {
		keys := binding.keys(s.workspace.Shortcuts)
		key := ""
		if len(keys) > 0 {
			key = keys[0]
		}
		sequence := qt.NewQKeySequence7(key, qt.QKeySequence__PortableText)
		editor := qt.NewQKeySequenceEdit3(sequence)
		sequence.Delete()
		editor.SetAccessibleName(binding.label)
		editor.SetClearButtonEnabled(true)
		editor.OnKeySequenceChanged(func(*qt.QKeySequence) { changed() })
		form.AddRow3(binding.label, editor.QWidget)
		editors = append(editors, editor)
	}
	return func() (map[string]string, string) {
		draft := make(map[string]string, len(editors))
		for i, binding := range s.shortcutBindings {
			draft[binding.id] = editors[i].KeySequence().ToStringWithFormat(qt.QKeySequence__PortableText)
		}
		return s.validateShortcuts(draft)
	}
}

func (s *shell) shortcutLabel(id string) string {
	for _, binding := range s.shortcutBindings {
		if binding.id != id {
			continue
		}
		sequence := binding.action.Shortcut()
		if sequence.IsEmpty() {
			return "Unassigned"
		}
		labels := []string{sequence.ToStringWithFormat(qt.QKeySequence__NativeText)}
		if sequence.ToStringWithFormat(qt.QKeySequence__PortableText) == binding.defaults[0] {
			for _, key := range binding.defaults[1:] {
				alias := qt.NewQKeySequence7(key, qt.QKeySequence__PortableText)
				labels = append(labels, alias.ToStringWithFormat(qt.QKeySequence__NativeText))
				alias.Delete()
			}
		}
		return strings.Join(labels, " or ")
	}
	return "Unassigned"
}

func (s *shell) shortcutAction(id string) *qt.QAction {
	for _, binding := range s.shortcutBindings {
		if binding.id == id {
			return binding.action
		}
	}
	return nil
}

func (s *shell) articleShortcut(event *qt.QKeyEvent) string {
	key := event.KeyCombination().ToCombined()
	for _, binding := range s.shortcutBindings {
		if !binding.inArticle {
			continue
		}
		sequence := binding.action.Shortcut()
		if sequence.Count() == 1 && sequence.OperatorSubscript(0).ToCombined() == key {
			return binding.id
		}
	}
	return ""
}
