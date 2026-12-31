package store

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"waraq/internal/freshrss"
)

func TestReaderMigrationAndRestore(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	old, err := sql.Open("sqlite3", path)
	check(t, err)
	_, err = old.Exec(schemaV1+schemaV2+schemaV3+`
		INSERT INTO accounts(id,endpoint,username) VALUES(1,'https://reader.example','alice');
		UPDATE settings SET active=1;
		INSERT INTO articles VALUES(1,'one','feed','Space','Orbit','Text','Text','https://example.org/one',42,0,1,'Jean');
		INSERT INTO image_feeds VALUES(1,'feed');
		INSERT INTO edits(account,article,flag,value) VALUES(1,'one',?,1);`, freshrss.Starred)
	check(t, err)
	check(t, old.Close())

	db := openTestDB(t, path)
	alice, err := db.Restore(ctx)
	check(t, err)
	item := Article{ID: "one", FeedID: "feed", Feed: "Space", Title: "Orbit", Author: "Jean", HTML: "Text",
		Text: "Text", URL: "https://example.org/one", Published: 42, Starred: true}
	edit := Edit{Revision: 1, ID: "one", Flag: freshrss.Starred, Value: true}
	if alice.ID != 1 || !slices.Equal(alice.Articles, []Article{item}) || !slices.Equal(alice.Pending, []Edit{edit}) ||
		!alice.ImageFeeds["feed"] || alice.ReaderFeeds != nil {
		t.Fatalf("unexpected migrated library: %+v", alice)
	}
	if err := db.SetReaderFeed(alice.ID, "", true); err == nil {
		t.Fatal("accepted permission for a missing feed ID")
	}
	for range 2 {
		check(t, db.SetReaderFeed(alice.ID, item.FeedID, true))
	}
	check(t, db.SaveReader(ctx, alice.ID, item.ID, item.URL, "<p>Full</p>", "Full"))
	bob, err := db.Import(ctx, endpoint, "bob", nil, []Article{item})
	check(t, err)
	if !slices.Equal(bob.Articles, []Article{item}) || bob.ReaderFeeds != nil {
		t.Fatal("reader data crossed accounts")
	}
	check(t, db.SaveReader(ctx, bob.ID, item.ID, item.URL, "<p>Other</p>", "Other"))
	item.Text, item.HTML, item.Starred = "New", "<p>New</p>", false
	_, err = db.Refresh(ctx, alice.ID, nil, []Article{item})
	check(t, err)
	check(t, db.Close())

	db = openTestDB(t, path)
	got, err := db.Restore(ctx)
	check(t, err)
	item.ReaderHTML, item.ReaderText, item.Starred = "<p>Full</p>", "Full", true
	if !slices.Equal(got.Articles, []Article{item}) || !slices.Equal(got.Pending, []Edit{edit}) ||
		!got.ReaderFeeds[item.FeedID] || !got.ImageFeeds[item.FeedID] {
		t.Fatalf("unexpected contents after refresh and restart: %+v", got)
	}
	check(t, db.SetReaderFeed(alice.ID, item.FeedID, false))
	got, err = db.Restore(ctx)
	check(t, err)
	if got.ReaderFeeds != nil || !got.ImageFeeds[item.FeedID] || !slices.Equal(got.Articles, []Article{item}) {
		t.Fatal("revocation should only affect the reader preference")
	}
}

func TestReaderURLChange(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	const original = "https://example.org/one"
	item := Article{ID: "one", URL: original}
	lib, err := db.Import(ctx, endpoint, "alice", nil, []Article{item})
	check(t, err)
	check(t, db.Activate(lib.ID))
	check(t, db.SaveReader(ctx, lib.ID, item.ID, original, "<p>Full</p>", "Full"))
	item.URL = "https://example.org/two"
	_, err = db.Refresh(ctx, lib.ID, nil, []Article{item})
	check(t, err)
	if err := db.SaveReader(ctx, lib.ID, item.ID, original, "<p>Stale</p>", "Stale"); err == nil {
		t.Fatal("accepted a response for the old URL")
	}
	got, err := db.Restore(ctx)
	check(t, err)
	if !slices.Equal(got.Articles, []Article{item}) {
		t.Fatalf("expected reader content to expire after URL change: %+v", got.Articles)
	}
}
