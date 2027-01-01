package store

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"waraq/internal/freshrss"
)

func TestTimelineMigrationAndFeedMetadata(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	old, err := sql.Open("sqlite3", path)
	check(t, err)
	_, err = old.Exec(schemaV1 + schemaV2 + schemaV3 + schemaV4 + schemaV5 + `
		INSERT INTO accounts(id,endpoint,username,view)
			VALUES(1,'https://reader.example','alice','{"FontSize":15,"Search":"orbit"}');
		UPDATE settings SET active=1,layout='{"Theme":"Dark"}';
		INSERT INTO feeds VALUES(1,'feed','Space','Science');`)
	check(t, err)
	check(t, old.Close())

	db := openTestDB(t, path)
	legacy, err := db.Restore(ctx)
	check(t, err)
	subs := []freshrss.Subscription{{ID: "feed", Title: "Space", Folder: "Science"}}
	if !slices.Equal(legacy.Subscriptions, subs) || legacy.View.Timeline != (Timeline{Excerpts: 2}) ||
		legacy.View.FontSize != 15 || legacy.View.Theme != "Dark" || legacy.View.Search != "orbit" {
		t.Fatalf("unexpected migrated library: %+v", legacy)
	}

	subs[0].IconURL = endpoint + "/f.php?h=a"
	subs[0].WebsiteURL = "https://space.example/observatory"
	subs = append(subs, freshrss.Subscription{ID: "second", Title: "Space", IconURL: endpoint + "/f.php?h=b"})
	_, err = db.Refresh(ctx, legacy.ID, subs, nil)
	check(t, err)
	check(t, db.Close())
	db = openTestDB(t, path)
	got, err := db.Restore(ctx)
	check(t, err)
	if !slices.Equal(got.Subscriptions, subs) {
		t.Fatalf("feed metadata after restart: %+v", got.Subscriptions)
	}
	subs[0].IconURL = ""
	subs[0].WebsiteURL = ""
	got, err = db.Refresh(ctx, legacy.ID, subs[:1], nil)
	check(t, err)
	if !slices.Equal(got.Subscriptions, subs[:1]) {
		t.Fatal("refresh kept stale feed metadata")
	}
}

func TestSharedTimeline(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	samples, err := db.Restore(ctx)
	check(t, err)
	if samples.View.Timeline != (Timeline{Excerpts: 2}) {
		t.Fatalf("new sample timeline: %+v", samples.View.Timeline)
	}
	want := Timeline{Density: "Compact", Excerpts: 0, OldestFirst: true, HideIcons: true, HideThumbnails: true}
	check(t, db.SaveView(0, View{Timeline: want}, false))
	alice, err := db.Import(ctx, endpoint, "alice", nil, nil)
	check(t, err)
	if alice.View.Timeline != want {
		t.Fatalf("lost shared sample settings: %+v", alice.View.Timeline)
	}
	check(t, db.Activate(alice.ID))
	alice.View.Search = "orbit"
	check(t, db.SaveView(alice.ID, alice.View, true))
	var raw []byte
	check(t, db.db.QueryRow("SELECT view FROM accounts WHERE id=?", alice.ID).Scan(&raw))
	var fields map[string]json.RawMessage
	check(t, json.Unmarshal(raw, &fields))
	if _, exists := fields["Timeline"]; exists {
		t.Fatal("shared timeline written to private account view")
	}
	samples, err = db.Restore(ctx)
	check(t, err)
	if samples.View.Timeline != want || samples.View.Search != "" {
		t.Fatalf("incorrect sample settings after disconnect: %+v", samples.View)
	}
	bob, err := db.Import(ctx, endpoint, "bob", nil, nil)
	check(t, err)
	bob.View.Timeline = Timeline{Excerpts: 3}
	check(t, db.SaveView(bob.ID, bob.View, false))
	check(t, db.Activate(alice.ID))
	got, err := db.Restore(ctx)
	check(t, err)
	if got.View.Timeline != bob.View.Timeline || got.View.Search != "orbit" {
		t.Fatalf("account switch lost timeline or changed search: %+v", got.View)
	}
}
