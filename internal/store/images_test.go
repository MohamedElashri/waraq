package store

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"waraq/internal/freshrss"
)

func TestImageMigrationAndIsolation(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	old, err := sql.Open("sqlite3", path)
	check(t, err)
	_, err = old.Exec(schemaV1 + schemaV2 + `
		INSERT INTO accounts(id,endpoint,username) VALUES(1,'https://reader.example','alice');
		UPDATE settings SET active=1;
		INSERT INTO articles VALUES(1,'one','feed','Space','Orbit','Text','Text','',42,0,1,'Jean');`)
	check(t, err)
	check(t, old.Close())

	db := openTestDB(t, path)
	alice, err := db.Restore(ctx)
	check(t, err)
	if alice.ID != 1 || alice.ImageFeeds != nil || len(alice.Articles) != 1 || alice.Articles[0].Author != "Jean" {
		t.Fatalf("unexpected migrated library: %+v", alice)
	}
	const url = "https://images.example/post.jpg"
	check(t, db.SaveImage(ctx, alice.ID, url, []byte("first")))
	var key []byte
	check(t, db.db.QueryRow("SELECT url_hash FROM images").Scan(&key))
	digest := sha256.Sum256([]byte(url))
	if !bytes.Equal(key, digest[:]) {
		t.Fatal("image URL must be stored as a digest")
	}
	if err := db.SetImageFeed(alice.ID, "", true); err == nil {
		t.Fatal("accepted permission for a missing feed ID")
	}
	subs := []freshrss.Subscription{{ID: "feed", Title: "Space"}}
	for range 2 {
		check(t, db.SetImageFeed(alice.ID, "feed", true))
		_, err = db.Refresh(ctx, alice.ID, subs, nil)
		check(t, err)
	}
	bob, err := db.Import(ctx, endpoint, "bob", subs, nil)
	check(t, err)
	got, err := db.Image(ctx, bob.ID, url)
	check(t, err)
	if got != nil || bob.ImageFeeds != nil {
		t.Fatal("cross-account cache hit or permission leak")
	}
	check(t, db.SaveImage(ctx, bob.ID, url, []byte("second")))
	check(t, db.Close())
	db = openTestDB(t, path)
	for id, want := range map[int64]string{alice.ID: "first", bob.ID: "second"} {
		got, err = db.Image(ctx, id, url)
		check(t, err)
		if string(got) != want {
			t.Fatal("lost cached image after restart")
		}
	}
	check(t, db.ClearImages(ctx))
	for _, id := range []int64{alice.ID, bob.ID} {
		got, err = db.Image(ctx, id, url)
		check(t, err)
		if got != nil {
			t.Fatal("image still cached after clear")
		}
	}
	alice.Subscriptions = subs
	alice.ImageFeeds = map[string]bool{"feed": true}
	restored, err := db.Restore(ctx)
	check(t, err)
	if !reflect.DeepEqual(alice, restored) {
		t.Fatalf("expected preserved permission and article after clear: %+v", restored)
	}
	check(t, db.SetImageFeed(alice.ID, "feed", false))
	restored, err = db.Restore(ctx)
	check(t, err)
	if restored.ImageFeeds != nil {
		t.Fatal("permission survived revocation")
	}
}

func TestImageCacheLimits(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	alice, err := db.Import(ctx, endpoint, "alice", nil, nil)
	check(t, err)
	bob, err := db.Import(ctx, endpoint, "bob", nil, nil)
	check(t, err)
	check(t, db.SaveImage(ctx, alice.ID, "a", []byte("old")))
	check(t, db.SaveImage(ctx, alice.ID, "b", []byte("old")))
	check(t, db.SaveImage(ctx, alice.ID, "a", []byte("new")))
	// Seed a full cache without thousands of separate commits.
	_, err = db.db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
		INSERT INTO images(account,url_hash,data) SELECT ?,i,zeroblob(1) FROM n`, imageLimit-2, bob.ID)
	check(t, err)
	check(t, db.SaveImage(ctx, bob.ID, "c", []byte("next")))
	var count int
	check(t, db.db.QueryRow("SELECT count(*) FROM images").Scan(&count))
	a, err := db.Image(ctx, alice.ID, "a")
	check(t, err)
	b, err := db.Image(ctx, alice.ID, "b")
	check(t, err)
	if count != imageLimit || string(a) != "new" || b != nil {
		t.Fatal("entry limit must evict the oldest write across accounts")
	}
	check(t, db.ClearImages(ctx))
	check(t, db.SaveImage(ctx, alice.ID, "first", []byte("old")))
	_, err = db.db.Exec("INSERT INTO images(account,url_hash,data) VALUES(?,1,zeroblob(?))", alice.ID, imageBytes-4)
	check(t, err)
	check(t, db.SaveImage(ctx, bob.ID, "last", []byte("four")))
	var total int
	check(t, db.db.QueryRow("SELECT count(*),sum(length(data)) FROM images").Scan(&count, &total))
	first, err := db.Image(ctx, alice.ID, "first")
	check(t, err)
	if count != 2 || total != 100<<20 || first != nil {
		t.Fatalf("unexpected image cache size after eviction: %d bytes in %d entries", total, count)
	}
}
