package store

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestHistoryCutoff(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Zurich")
	check(t, err)
	now := time.Date(2026, 3, 30, 12, 0, 0, 0, zone)
	// The previous day is 23 hours long.
	want := time.Date(2026, 3, 29, 0, 0, 0, 0, zone).Unix()
	if (HistoryLimit{Days: 2}).Cutoff(now) != want || (HistoryLimit{Count: 2}).Cutoff(now) != 0 {
		t.Fatal("age limit did not start at local midnight")
	}
}

func TestSharedHistory(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	db := openTestDB(t, path)
	alice, err := db.Import(ctx, endpoint, "alice", nil, nil)
	check(t, err)
	alice.View.FullHistoryHead = "head"
	alice.View.Search = "orbit"
	alice.View.Theme = "Dark"
	check(t, db.SaveView(alice.ID, alice.View, true))
	complete, err := db.Import(ctx, endpoint, "alice", nil, nil)
	check(t, err)
	if complete.View.FullHistoryHead != "head" {
		t.Fatal("lost the account's full history marker")
	}
	limit := HistoryLimit{Days: 2}
	check(t, db.SetHistoryLimit(ctx, limit))
	check(t, db.Close())
	db = openTestDB(t, path)
	signedOut, err := db.Restore(ctx)
	check(t, err)
	if signedOut.ID != 0 || signedOut.View.History != limit || signedOut.View.Theme != "Dark" || signedOut.View.FullHistoryHead != "" {
		t.Fatal("history preference did not persist independently of account data")
	}
	now := time.Now()
	cutoff := limit.Cutoff(now)
	items := []Article{
		{ID: "boundary", Published: cutoff, Read: true},
		{ID: "unread", Published: cutoff - 2},
		{ID: "starred", Published: cutoff - 3, Read: true, Starred: true},
		{ID: "undated", Read: true},
	}
	expired := Article{ID: "old", Published: cutoff - 1, Read: true}
	bob, err := db.Import(ctx, endpoint, "bob", nil, append(items, expired))
	check(t, err)
	if !slices.Equal(bob.Articles, items) || bob.View.History != limit {
		t.Fatal("import lost protected articles or retained expired read history")
	}
	updated, err := db.Refresh(ctx, alice.ID, nil, append(items, expired))
	check(t, err)
	if !slices.Equal(updated.Articles, items) || updated.View.Search != "orbit" || updated.View.FullHistoryHead != "" {
		t.Fatal("refresh did not trim history, invalidate the full import or preserve the search")
	}
	check(t, db.SetHistoryLimit(ctx, HistoryLimit{}))
	check(t, db.Activate(alice.ID))
	check(t, db.Append(ctx, alice.ID, []Article{expired}))
	got, err := db.Restore(ctx)
	check(t, err)
	if got.View.FullHistoryHead != "" || !slices.Contains(got.Articles, expired) {
		t.Fatal("returning to unlimited history must allow a full import")
	}
}

func TestInvalidHistory(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	for _, invalid := range []HistoryLimit{{Count: -1}, {Days: -1}, {Count: 1, Days: 1}} {
		if err := db.SetHistoryLimit(ctx, invalid); err == nil {
			t.Fatalf("accepted invalid limit %+v", invalid)
		}
	}
	_, err := db.db.Exec(`UPDATE settings SET layout='{"History":{"Count":1,"Days":1}}'`)
	check(t, err)
	items := []Article{{ID: "a", Published: 2, Read: true}, {ID: "b", Published: 1, Read: true}}
	lib, err := db.Import(ctx, endpoint, "alice", nil, items)
	check(t, err)
	if lib.View.History != (HistoryLimit{}) || !slices.Equal(lib.Articles, items) {
		t.Fatal("invalid retention setting must not prune history")
	}
}

func TestReadLaterRetention(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	rows := []Article{{ID: "old", Published: 1, Read: true}, {ID: "new", Published: 2, Read: true}}
	lib, err := db.Import(ctx, endpoint, "alice", nil, rows)
	check(t, err)
	check(t, db.Activate(lib.ID))
	check(t, db.SetReadLater(lib.ID, "old", true))
	check(t, db.SetHistoryLimit(ctx, HistoryLimit{Count: 1}))
	got, err := db.Refresh(ctx, lib.ID, nil, rows)
	check(t, err)
	if len(got.Articles) != 2 || !got.Articles[1].Later || got.Articles[1].Starred || len(got.Pending) != 0 {
		t.Fatal("read later was lost or synced")
	}
	check(t, db.SetReadLater(lib.ID, "old", false))
	got, err = db.Restore(ctx)
	check(t, err)
	if len(got.Articles) != 1 || got.Articles[0].ID != "new" {
		t.Fatal("retention did not resume")
	}
}
