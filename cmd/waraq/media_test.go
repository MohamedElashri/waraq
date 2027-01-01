package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkArticleMedia(t *testing.T) {
	t.Helper()
	const audio = "https://cdn.example.org/episode?format=mp3"
	const video = "https://example.org/clip"
	input := []freshrss.Item{
		{ID: "media", Title: "Interview", URL: "https://example.org/article", Published: 3,
			HTML: `<p>First line.</p><video src="/clip"></video><iframe src="https://example.org/embed"></iframe>
				<audio src="/private?auth="></audio>`,
			Enclosures: []freshrss.Enclosure{
				{Href: audio, Type: "audio/mpeg"},
				{Href: "file:///tmp/movie", Type: "video/mp4"},
				{Href: "https://example.org/cover", Type: "image/png"},
				{Href: "https://example.org/private?access_token=", Type: "audio/mpeg"},
			}},
		{ID: "plain", Title: "Text article", HTML: "<p>Body</p>", Published: 2},
	}
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	ctx := t.Context()
	library, err := db.Import(ctx, "https://reader.example.org", "reader", nil, cacheItems(input))
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(library.ID); err != nil {
		t.Fatal(err)
	}
	library, err = db.Restore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(library.Articles[0].Enclosures, "access_token") {
		t.Fatal("structured enclosure should omit credential-bearing URLs")
	}
	var opened []string
	s := newShell(nil, func(link *qt.QUrl) bool {
		opened = append(opened, link.ToString())
		return true
	})
	defer s.Delete()
	s.db = db
	s.showLibrary(library)
	qt.QCoreApplication_ProcessEvents()
	m := &s.media
	actions := m.menu.Actions()
	if !m.bar.IsVisible() || len(actions) != 2 || actions[0].Text() != "Open Audio" ||
		actions[1].Text() != "Open Video" || len(opened) != 0 {
		t.Fatal("expected audio and video actions without automatic opening")
	}
	settings := s.appearance
	settings.LinkAction = copyReaderLink
	s.applyAppearance(settings)
	actions[0].Trigger()
	if !slices.Equal(opened, []string{audio}) || s.current.read {
		t.Fatalf("media action should open the browser without marking the article read: %v", opened)
	}
	s.openArticleMedia("file:///tmp/local")
	s.openArticleMedia("https://user@example.org/private")
	s.openArticleMedia("https://example.org/private?token=")
	if len(opened) != 1 {
		t.Fatal("invalid links reached the external opener")
	}
	items := slices.Clone(s.items)
	items[0].enclosures = ""
	s.load(items)
	qt.QCoreApplication_ProcessEvents()
	if !m.bar.IsVisible() || m.button.Text() != "Open Video" {
		t.Fatal("replacing enclosures on the current article should update the media section")
	}
	m.button.Click()
	if !slices.Equal(opened, []string{audio, video}) {
		t.Fatalf("single-video button opened %v", opened)
	}
	s.previewRow(1)
	if m.bar.IsVisible() || len(m.menu.Actions()) != 0 {
		t.Fatal("a plain article retained another article's media section")
	}
}
