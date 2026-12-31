package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestPositionMigrationAndRestore(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	old, err := sql.Open("sqlite3", path)
	check(t, err)
	_, err = old.Exec(schemaV1 + schemaV2 + schemaV3 + schemaV4 + `
		INSERT INTO accounts(id,endpoint,username,view)
			VALUES(1,'https://reader.example','alice','{"Article":"one","Scroll":74,"ReaderView":true}');
		UPDATE settings SET active=1;
		INSERT INTO articles VALUES(1,'one','feed','Space','Orbit','Text','Text','https://example.org/one',
			42,0,1,'Jean','<p>Full</p>','Full');`)
	check(t, err)
	check(t, old.Close())

	db := openTestDB(t, path)
	legacy, err := db.Restore(ctx)
	check(t, err)
	if legacy.View.Scroll != 74 || !legacy.View.ReaderView || legacy.View.Article != "one" ||
		len(legacy.Articles) != 1 || legacy.Articles[0].Positions != (Positions{}) || legacy.Articles[0].ReaderText != "Full" {
		t.Fatal("migration lost legacy view state or article data")
	}
	check(t, db.Append(ctx, legacy.ID, []Article{{ID: "two"}}))
	first := Positions{Feed: Position{23, 100}, Reader: Position{74, 200}}
	second := Positions{Feed: Position{99, 150}}
	view := legacy.View
	view.Changes = map[string]Positions{"one": first, "two": second, "absent": first}
	check(t, db.SaveView(legacy.ID, view, false))
	check(t, db.Close())

	db = openTestDB(t, path)
	got, err := db.Restore(ctx)
	check(t, err)
	if len(got.Articles) != 2 || got.Articles[0].Positions != first || got.Articles[1].Positions != second ||
		got.View.Changes != nil {
		t.Fatal("restart did not restore independent article positions")
	}
	item := got.Articles[0]
	other, err := db.Import(ctx, endpoint, "bob", nil, []Article{item})
	check(t, err)
	if other.Articles[0].Positions != (Positions{}) {
		t.Fatal("import copied positions across accounts")
	}
	item.Title = "Updated"
	got, err = db.Refresh(ctx, legacy.ID, nil, []Article{item})
	check(t, err)
	if got.Articles[0].Positions != first {
		t.Fatal("refresh reset reading positions")
	}
	item.URL = "https://example.org/revised"
	got, err = db.Refresh(ctx, legacy.ID, nil, []Article{item})
	check(t, err)
	feedOnly := Positions{Feed: first.Feed}
	if got.Articles[0].Positions != feedOnly {
		t.Fatal("changed URL should reset only the Reader View position")
	}
	view.Changes = map[string]Positions{"one": first}
	check(t, db.SaveView(legacy.ID, view, true))
	got, err = db.Import(ctx, endpoint, "alice", nil, nil)
	check(t, err)
	if got.Articles[0].Positions != feedOnly || got.Articles[1].Positions != second {
		t.Fatal("disconnect restored stale reader position or changed an untouched article")
	}
}

func TestPositionSaveRollback(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	lib, err := db.Import(ctx, endpoint, "alice", nil, []Article{{ID: "one"}})
	check(t, err)
	check(t, db.Activate(lib.ID))
	_, err = db.db.Exec(`CREATE TRIGGER reject_position BEFORE UPDATE OF feed_scroll ON articles
		BEGIN SELECT RAISE(ABORT, 'position failed'); END`)
	check(t, err)
	view := View{Article: "one", Changes: map[string]Positions{"one": {Feed: Position{10, 100}}}}
	if err = db.SaveView(lib.ID, view, true); err == nil {
		t.Fatal("expected position write to fail")
	}
	got, err := db.Restore(ctx)
	check(t, err)
	if got.ID != lib.ID || got.View.Article != "" || got.Articles[0].Positions != (Positions{}) {
		t.Fatal("position failure partially committed view or disconnect")
	}
}
