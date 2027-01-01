package main

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkAutomaticReader(t *testing.T) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	const optedIn, other = "feed/1", "feed/2"
	lib, err := db.Import(t.Context(), "https://example.invalid", "reader", []freshrss.Subscription{
		{ID: optedIn, Title: "Offline feed"}, {ID: other, Title: "Other feed"},
	}, []store.Article{{ID: "old", FeedID: optedIn, Published: 1, URL: "https://example.org/old"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	s.showLibrary(lib)
	var calls atomic.Int32
	s.full.fetch = func(_ context.Context, address string) ([]byte, error) {
		calls.Add(1)
		if address != "https://example.org/new" {
			t.Error("automatic reader requested an old or opted-out article")
		}
		return []byte("<article>" + strings.Repeat("<p>This new article can be read offline after syncing the feed.</p>", 30) + "</article>"), nil
	}
	c := s.session
	s.setAutomaticReader(c, "feed:"+optedIn, true)
	if calls.Load() != 0 || !c.autoReaderFeeds[optedIn] {
		t.Fatal("enabling automatic downloads must not backfill the feed")
	}
	c.client = &freshrss.Client{}
	lib, err = db.Refresh(t.Context(), lib.ID, lib.Subscriptions, []store.Article{
		{ID: "new", FeedID: optedIn, Published: 4, URL: "https://example.org/new"},
		{ID: "other", FeedID: other, Published: 3, URL: "https://example.org/other"},
		{ID: "http", FeedID: optedIn, Published: 2, URL: "http://example.org/http"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.queueAutomaticReader(lib.Articles)
	s.load(articles(c.subs, lib.Articles))
	s.runAutomaticReader()
	waitForGUI(t, func() bool { return len(c.autoReader.queue) == 0 })
	saved, err := db.Restore(t.Context())
	if err != nil || calls.Load() != 1 || !saved.View.AutoReaderFeeds[optedIn] || saved.Articles[0].ID != "new" || saved.Articles[0].ReaderText == "" {
		t.Fatal("automatic full text or the feed preference did not persist")
	}
	for _, a := range saved.Articles[1:] {
		if a.ReaderText != "" {
			t.Fatal("automatic download touched an ineligible article")
		}
	}
	s.setAutomaticReader(c, "feed:"+optedIn, false)
	if c.autoReaderFeeds[optedIn] {
		t.Fatal("disabling automatic downloads did not revoke the feed preference")
	}
	s.Close()
}
