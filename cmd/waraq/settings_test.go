package main

import (
	"path/filepath"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkSettings(t *testing.T) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), "https://example.invalid", "reader",
		[]freshrss.Subscription{{ID: "feed", Title: "Field Notes"}},
		[]store.Article{{ID: "one", FeedID: "feed", Title: "Morning", HTML: "<p>Body</p>"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	s.showLibrary(lib)
	s.showSettings()
	qt.QCoreApplication_ProcessEvents()
	d := qt.QApplication_ActiveModalWidget()
	if d == nil || d.WindowTitle() != "Settings" {
		t.Fatal("expected Settings")
	}

	widget := func(class, name string) *qt.QWidget {
		t.Helper()
		nodes := d.Children()
		for len(nodes) > 0 {
			node := nodes[0]
			nodes = append(nodes[1:], node.Children()...)
			if node.Inherits(class) {
				w := qt.UnsafeNewQWidget(node.UnsafePointer())
				if w.AccessibleName() == name {
					return w
				}
			}
		}
		t.Fatalf("missing %s %q", class, name)
		return nil
	}
	choose := func(name, value string) {
		t.Helper()
		w := widget("QComboBox", name)
		qt.UnsafeNewQComboBox(w.UnsafePointer()).SetCurrentText(value)
	}
	chooseFont := func(name string) string {
		t.Helper()
		box := qt.UnsafeNewQComboBox(widget("QComboBox", name).UnsafePointer())
		box.SetFocus()
		box.ShowPopup()
		defer box.HidePopup()
		qt.QCoreApplication_ProcessEvents()
		view := box.View()
		if !view.IsVisible() || (box.Count() > box.MaxVisibleItems() && !view.VerticalScrollBar().IsVisible()) {
			t.Fatalf("%s did not open a scrollable font list", name)
		}
		for _, key := range []qt.Key{qt.Key_Down, qt.Key_Return} {
			e := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(key), qt.NoModifier)
			qt.QCoreApplication_SendEvent(view.QObject, e.QEvent)
			e.Delete()
		}
		if box.CurrentIndex() != 1 || view.IsVisible() {
			t.Fatalf("could not select a font by keyboard in %s", name)
		}
		return box.CurrentText()
	}
	toggle := func(name string) {
		t.Helper()
		w := widget("QCheckBox", name)
		qt.UnsafeNewQCheckBox(w.UnsafePointer()).Click()
	}
	spin := func(name string, value int) {
		t.Helper()
		w := widget("QSpinBox", name)
		qt.UnsafeNewQSpinBox(w.UnsafePointer()).SetValue(value)
	}
	category := qt.UnsafeNewQListWidget(widget("QListWidget", "Settings categories").UnsafePointer())
	buttons := qt.UnsafeNewQDialogButtonBox(widget("QDialogButtonBox", "").UnsafePointer())
	for i, name := range []string{"Appearance", "Reading", "Library", "Sync & Offline", "Shortcuts"} {
		if item := category.Item(i); item == nil || item.Text() != name {
			t.Fatalf("expected category %q", name)
		}
	}

	theme := qt.UnsafeNewQComboBox(widget("QComboBox", "App theme").UnsafePointer())
	model := qt.UnsafeNewQStandardItemModel(theme.Model().UnsafePointer())
	for _, heading := range []string{"Light themes", "Dark themes"} {
		i := theme.FindText(heading)
		if i < 0 || model.Item(i).Flags() != qt.NoItemFlags {
			t.Fatalf("missing theme group heading %q", heading)
		}
	}
	const selectedTheme = "Midnight"
	choose("App theme", selectedTheme)
	choose("Accent color", "Amber")
	interfaceFont := chooseFont("Interface font")
	spin("Interface size", 16)
	choose("Workspace layout", "Library on right")
	category.SetCurrentRow(1)
	readingFont := chooseFont("Latin font")
	arabicFont := chooseFont("Arabic font")
	spin("Text size", 17)
	choose("Text alignment", "Justified")
	choose("Default article view", "Prefer saved Reader View")
	choose("Link clicks", "Copy address")
	toggle("Show author and publication date")
	toggle("Mark read when leaving an article")
	category.SetCurrentRow(2)
	choose("Article order", "Oldest first")
	toggle("Hide read feeds")
	category.SetCurrentRow(3)
	choose("Article history", "By publication date")
	choose("Automatic refresh", "Every 5 minutes")
	toggle("Show notifications for new articles")
	spin("Minimum new unread articles", 3)
	if s.appearance != defaultAppearance() || s.workspace.Layout != columns || s.notify.IsChecked() || !s.readOnLeave.IsChecked() {
		t.Fatal("draft preferences affected the reader before Apply")
	}
	buttons.Button(qt.QDialogButtonBox__Apply).Click()
	if s.appearance.Theme != selectedTheme || s.appearance.FontSize != 17 || s.appearance.AccentColor != "amber" ||
		s.appearance.InterfaceFont != interfaceFont || s.appearance.FontFamily != readingFont ||
		s.appearance.ArabicFontFamily != arabicFont ||
		s.appearance.InterfaceSize != 16 || s.appearance.TextAlignment != "justify" ||
		s.appearance.DefaultReaderView != savedReaderView || s.appearance.LinkAction != copyReaderLink ||
		!s.appearance.HideArticleDetails || s.syncMinutes != 5 || s.notificationMin != 3 || s.workspace.Layout != mirrored ||
		!s.timeline.OldestFirst || !s.hideReadFeeds.IsChecked() || s.readOnLeave.IsChecked() || !s.notify.IsChecked() {
		t.Fatal("Apply did not update the reader and account preferences")
	}
	wantHistory := store.HistoryLimit{Days: 30}
	restored, err := db.Restore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	v := restored.View
	if v.Appearance != s.appearance || v.Workspace.Layout != mirrored || !v.Workspace.HideReadFeeds ||
		!v.Timeline.OldestFirst || !v.ManualRead || !v.Notify || v.History != wantHistory ||
		v.SyncMinutes != 5 || v.NotificationMin != 3 {
		t.Fatalf("Apply did not persist preferences: %+v", v)
	}
	category.SetCurrentRow(0)
	choose("App theme", "Light")
	buttons.Button(qt.QDialogButtonBox__Cancel).Click()
	qt.QCoreApplication_ProcessEvents()
	if s.appearance.Theme != selectedTheme || qt.QApplication_ActiveModalWidget() != nil {
		t.Fatal("Cancel discarded an already applied theme or left Settings open")
	}
	s.Close()
}
