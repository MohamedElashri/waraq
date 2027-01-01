package main

import (
	"path/filepath"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func checkCacheStorage(t *testing.T) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	ctx := t.Context()
	const articleURL = "https://example.test/article"
	lib, err := db.Import(ctx, "https://example.test/api/greader.php", "reader", nil, []store.Article{
		{ID: "one", Title: "One", URL: articleURL, HTML: strings.Repeat("x", 512)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.SaveReader(ctx, lib.ID, "one", articleURL, strings.Repeat("x", 256), "test"); err != nil {
		t.Fatal(err)
	}
	const imageURL = "https://example.test/image"
	if err = db.SaveImage(ctx, lib.ID, imageURL, []byte(strings.Repeat("x", 1<<20))); err != nil {
		t.Fatal(err)
	}
	if err = db.ClearImages(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.SaveImage(ctx, lib.ID, imageURL, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	defer s.cancelRequests()
	s.db = db
	s.showLibrary(lib)
	s.showSettings()
	qt.QCoreApplication_ProcessEvents()
	find := func(root *qt.QWidget, class string, matches func(*qt.QObject) bool) *qt.QObject {
		t.Helper()
		nodes := root.Children()
		for len(nodes) > 0 {
			node := nodes[0]
			nodes = append(nodes[1:], node.Children()...)
			if node.Inherits(class) && matches(node) {
				return node
			}
		}
		t.Fatalf("missing %s in %s", class, root.WindowTitle())
		return nil
	}
	settings := s.settings.QWidget
	categories := qt.UnsafeNewQListWidget(find(settings, "QListWidget", func(node *qt.QObject) bool {
		return qt.UnsafeNewQWidget(node.UnsafePointer()).AccessibleName() == "Settings categories"
	}).UnsafePointer())
	for i := range categories.Count() {
		if categories.Item(i).Text() == "Sync & Offline" {
			categories.SetCurrentRow(i)
			break
		}
	}
	button := func(parent *qt.QWidget, text string) *qt.QPushButton {
		t.Helper()
		return qt.UnsafeNewQPushButton(find(parent, "QPushButton", func(node *qt.QObject) bool {
			return qt.UnsafeNewQPushButton(node.UnsafePointer()).Text() == text
		}).UnsafePointer())
	}
	open := button(settings, "&Cache Storage...")
	if !open.IsEnabled() || !open.IsVisible() {
		t.Fatal("Cache Storage is unavailable from Sync & Offline")
	}
	open.Click()
	d := qt.QApplication_ActiveModalWidget()
	if d == nil || d.WindowTitle() != "Cache Storage" {
		t.Fatal("cache storage dialog did not open")
	}
	form := qt.UnsafeNewQFormLayout(find(d, "QFormLayout", func(*qt.QObject) bool { return true }).UnsafePointer())
	usage := func(name string) *qt.QLabel {
		t.Helper()
		for row := range form.RowCount() {
			label := form.ItemAt(row, qt.QFormLayout__LabelRole).Widget()
			if qt.UnsafeNewQLabel(label.UnsafePointer()).Text() == name {
				field := form.ItemAt(row, qt.QFormLayout__FieldRole).Widget()
				return qt.UnsafeNewQLabel(field.UnsafePointer())
			}
		}
		t.Fatalf("missing cache usage for %s", name)
		return nil
	}
	compact := button(d, "&Compact Database")
	progress := qt.UnsafeNewQProgressBar(find(d, "QProgressBar", func(*qt.QObject) bool { return true }).UnsafePointer())
	waitForGUI(t, compact.IsEnabled)
	locale := qt.NewQLocale()
	defer locale.Delete()
	if usage("Feed article content").Text() != locale.FormattedDataSize(512) ||
		usage("Full Reader View content").Text() != locale.FormattedDataSize(260) ||
		usage("Cached images").Text() != locale.FormattedDataSize(5) {
		t.Fatal("storage dialog did not display the fixture's cache sizes")
	}
	size := usage("Total database size")
	before := size.Text()
	compact.Click()
	if compact.IsEnabled() || !progress.IsVisible() || !button(d, "Cancel Compaction").IsVisible() {
		t.Fatal("compaction should show progress and a cancel action")
	}
	waitForGUI(t, compact.IsEnabled)
	find(d, "QLabel", func(node *qt.QObject) bool {
		return qt.UnsafeNewQLabel(node.UnsafePointer()).Text() == "Database compacted."
	})
	if before == size.Text() || progress.IsVisible() {
		t.Fatal("compaction did not refresh the displayed size")
	}
	d.Close()
	s.settings.Close()
}
