package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"waraq/internal/freshrss"
)

const endpoint = "https://reader.example"

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func openTestDB(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	check(t, err)
	t.Cleanup(func() { check(t, db.Close()) })
	return db
}

func TestImportMissingFlags(t *testing.T) {
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	items := []Article{{ID: "story", Read: true, Starred: true}}
	_, err := db.Import(t.Context(), endpoint, "reader", nil, items)
	check(t, err)
	items[0] = Article{ID: "story", Title: "Updated", MissingFlags: true}
	lib, err := db.Import(t.Context(), endpoint, "reader", nil, items)
	check(t, err)
	if a := lib.Articles[0]; !a.Read || !a.Starred || a.Title != "Updated" {
		t.Fatal("incomplete server metadata overwrote cached flags")
	}
	items[0].MissingFlags = false
	lib, err = db.Import(t.Context(), endpoint, "reader", nil, items)
	check(t, err)
	if a := lib.Articles[0]; a.Read || a.Starred {
		t.Fatal("explicitly empty server flags should clear read and star")
	}
}

func TestMigrationAndPrivacy(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", root)
	path, err := Path()
	check(t, err)
	if path != filepath.Join(root, "waraq", "library.db") {
		t.Fatalf("unexpected library path %q", path)
	}
	db := openTestDB(t, path)
	for name, want := range map[string]os.FileMode{filepath.Dir(path): 0700, path: 0600} {
		info, err := os.Stat(name)
		check(t, err)
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode %o, want %o", name, got, want)
		}
	}
	var version int
	check(t, db.db.QueryRow("PRAGMA user_version").Scan(&version))
	if version != 12 {
		t.Fatalf("initial schema version %d", version)
	}
	_, err = db.db.Exec("PRAGMA user_version=999")
	check(t, err)
	check(t, db.Close())
	if newer, err := Open(path); err == nil {
		check(t, newer.Close())
		t.Fatal("opened an unsupported schema")
	}
}

func TestAuthorMigration(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	old, err := sql.Open("sqlite3", path)
	check(t, err)
	_, err = old.Exec(schemaV1+`
		INSERT INTO accounts(id,endpoint,username) VALUES(1,'https://reader.example','alice');
		UPDATE settings SET active=1;
		INSERT INTO articles VALUES(1,'one','feed','Space','Orbit','Text','Text','',42,0,1);
		INSERT INTO edits(account,article,flag,value) VALUES(1,'one',?,1);`, freshrss.Starred)
	check(t, err)
	check(t, old.Close())

	db := openTestDB(t, path)
	got, err := db.Restore(ctx)
	check(t, err)
	item := Article{ID: "one", FeedID: "feed", Feed: "Space", Title: "Orbit", HTML: "Text", Text: "Text", Published: 42, Starred: true}
	edit := Edit{Revision: 1, ID: "one", Flag: freshrss.Starred, Value: true}
	if got.ID != 1 || !slices.Equal(got.Articles, []Article{item}) || !slices.Equal(got.Pending, []Edit{edit}) {
		t.Fatalf("migration changed existing data: %+v", got)
	}
	item.Author = "Ada"
	_, err = db.Refresh(ctx, got.ID, nil, []Article{item})
	check(t, err)
	check(t, db.Close())
	got, err = openTestDB(t, path).Restore(ctx)
	check(t, err)
	if !slices.Equal(got.Articles, []Article{item}) {
		t.Fatalf("lost author after refresh and restart: %+v", got.Articles)
	}
}

func TestAccountRestoreAndDisconnect(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	db := openTestDB(t, path)
	subs := []freshrss.Subscription{{ID: "feed", Title: "Space", Folder: "Science"}}
	items := []Article{{ID: "item", FeedID: "feed", Feed: "Space", Title: "Orbit", Author: "Jean", Published: 42,
		HTML: "<p>Planet</p>", Text: "Planet", URL: "https://example.org/planet", Starred: true}}
	lib, err := db.Import(ctx, endpoint, "alice", subs, items)
	check(t, err)
	check(t, db.Activate(lib.ID))
	edit, err := db.Change(lib.ID, "item", freshrss.Read, true)
	check(t, err)
	view := View{Scope: "feed:feed", Search: "planet", Article: "item", Scroll: 43,
		ListScroll: 7, Appearance: Appearance{FontSize: 13}, Geometry: []byte{0, 5}, Splitter: []byte{6, 0}}
	check(t, db.SaveView(lib.ID, view, false))
	check(t, db.Close())
	db = openTestDB(t, path)

	items[0].Read = true
	want := Library{ID: lib.ID, Endpoint: endpoint, User: "alice", Subscriptions: subs,
		Articles: items, Pending: []Edit{edit}, View: view}
	for _, account := range [][2]string{{endpoint, "bob"}, {"https://other.example", "alice"}} {
		other, err := db.Import(ctx, account[0], account[1], nil, []Article{{ID: "item"}})
		check(t, err)
		if other.ID == lib.ID || len(other.Pending) != 0 || len(other.Subscriptions) != 0 ||
			!slices.Equal(other.Articles, []Article{{ID: "item"}}) {
			t.Fatalf("account isolation failed: %+v", other)
		}
		check(t, db.Acknowledge(ctx, other.ID, edit.Revision))
	}
	got, err := db.Restore(ctx)
	check(t, err)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("restored %+v, want %+v", got, want)
	}
	check(t, db.SaveView(lib.ID, view, true))
	hidden, err := db.Restore(ctx)
	check(t, err)
	layout := View{Geometry: view.Geometry, Splitter: view.Splitter, Appearance: view.Appearance}
	if !reflect.DeepEqual(hidden, Library{View: layout}) {
		t.Fatalf("disconnect should expose only layout: %+v", hidden)
	}
	again, err := db.Import(ctx, endpoint, "alice", subs, nil)
	check(t, err)
	if !reflect.DeepEqual(again, want) {
		t.Fatalf("lost hidden library: %+v", again)
	}
}

func TestReimportAndPendingRevisions(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	items := []Article{{ID: "one", Published: 2}}
	subs := []freshrss.Subscription{{ID: "feed", Folder: "First"}}
	lib, err := db.Import(ctx, endpoint, "alice", subs, items)
	check(t, err)
	check(t, db.Activate(lib.ID))
	old, err := db.Change(lib.ID, "one", freshrss.Read, true)
	check(t, err)
	_, err = db.Change(lib.ID, "one", freshrss.Read, false)
	check(t, err)
	latest, err := db.Change(lib.ID, "one", freshrss.Read, true)
	check(t, err)
	check(t, db.Acknowledge(ctx, lib.ID, old.Revision))
	older := Article{ID: "two", Published: 1}
	check(t, db.Append(ctx, lib.ID, []Article{{ID: "one", Title: "Duplicate"}, older}))
	bad := freshrss.Subscription{ID: "duplicate"}
	if _, err := db.Import(ctx, endpoint, "alice", []freshrss.Subscription{bad, bad}, nil); err == nil {
		t.Fatal("expected duplicate subscription IDs to fail")
	}
	before, err := db.Restore(ctx)
	check(t, err)
	first := items[0]
	first.Read = true
	if !slices.Equal(before.Subscriptions, subs) || !slices.Equal(before.Articles, []Article{first, older}) {
		t.Fatalf("overlapping page or failed import changed the library: %+v", before)
	}
	subs[0].Folder = "Second"
	items[0].Title = "Updated"
	items[0].Starred = true
	for range 2 {
		got, err := db.Import(ctx, endpoint, "alice", subs, items)
		check(t, err)
		want := items[0]
		want.Read = true
		if got.ID != lib.ID || !slices.Equal(got.Pending, []Edit{latest}) ||
			!slices.Equal(got.Subscriptions, subs) || !slices.Equal(got.Articles, []Article{want, older}) {
			t.Fatalf("unexpected reimport: %+v", got)
		}
	}
	check(t, db.Acknowledge(ctx, lib.ID, latest.Revision))
	got, err := db.Import(ctx, endpoint, "alice", subs, items)
	check(t, err)
	if len(got.Pending) != 0 || !slices.Equal(got.Articles, []Article{items[0], older}) {
		t.Fatalf("server flag did not apply after acknowledgement: %+v", got)
	}
}

func TestChangeManyRevisions(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	db := openTestDB(t, path)
	items := []Article{{ID: "one", Published: 2}, {ID: "two", Published: 1}}
	alice, err := db.Import(ctx, endpoint, "alice", nil, items)
	check(t, err)
	bob, err := db.Import(ctx, endpoint, "bob", nil, items)
	check(t, err)
	check(t, db.Activate(alice.ID))
	star, err := db.Change(alice.ID, "one", freshrss.Starred, true)
	check(t, err)
	ids := []string{"two", "one"}
	first, err := db.ChangeMany(ctx, alice.ID, ids, freshrss.Read, true)
	check(t, err)
	got, err := db.Restore(ctx)
	check(t, err)
	if len(first) != 2 || !got.Articles[0].Read || !got.Articles[1].Read ||
		!slices.Equal(got.Pending, slices.Concat([]Edit{star}, first)) {
		t.Fatalf("batch did not match the stored changes: %+v", got)
	}

	// Undo the batch after both uploads have been attempted.
	for _, edit := range first {
		claimed, err := db.Claim(ctx, alice.ID, edit.Revision)
		check(t, err)
		if !claimed {
			t.Fatalf("could not claim %v", edit)
		}
	}
	undo, err := db.ChangeMany(ctx, alice.ID, ids, freshrss.Read, false)
	check(t, err)
	if len(undo) != 2 || undo[0].Revision <= first[1].Revision || undo[1].Revision <= undo[0].Revision {
		t.Fatalf("expected fresh revisions in input order: %+v then %+v", first, undo)
	}
	for i, edit := range undo {
		if edit.ID != ids[i] || edit.Flag != freshrss.Read || edit.Value {
			t.Fatalf("unexpected undo edit: %+v", edit)
		}
		check(t, db.Acknowledge(ctx, alice.ID, first[i].Revision))
		check(t, db.Acknowledge(ctx, bob.ID, edit.Revision))
	}
	check(t, db.Close())
	db = openTestDB(t, path)
	got, err = db.Restore(ctx)
	check(t, err)
	want := slices.Clone(items)
	want[0].Starred = true
	if !slices.Equal(got.Articles, want) || !slices.Equal(got.Pending, slices.Concat([]Edit{star}, undo)) {
		t.Fatalf("stale acknowledgement or restart lost edits: %+v", got)
	}
	other, err := db.load(ctx, bob.ID)
	check(t, err)
	if !reflect.DeepEqual(other, bob) {
		t.Fatalf("changed another account: %+v", other)
	}
}

func TestChangeManyRollback(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	alice, err := db.Import(ctx, endpoint, "alice", nil, []Article{{ID: "one"}, {ID: "two", Starred: true}})
	check(t, err)
	_, err = db.Import(ctx, endpoint, "bob", nil, []Article{{ID: "other"}})
	check(t, err)
	_, err = db.Change(alice.ID, "one", freshrss.Starred, true)
	check(t, err)
	before, err := db.load(ctx, alice.ID)
	check(t, err)
	if edits, err := db.ChangeMany(ctx, alice.ID, []string{"one", "two", "other"}, freshrss.Starred, false); err == nil || len(edits) > 0 {
		t.Fatalf("accepted partial batch: %+v, %v", edits, err)
	}
	if _, err := db.ChangeMany(ctx, alice.ID, []string{"one"}, "unknown", true); err == nil {
		t.Fatal("accepted unknown flag")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := db.ChangeMany(cancelled, alice.ID, []string{"one"}, freshrss.Starred, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	after, err := db.load(ctx, alice.ID)
	check(t, err)
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("failed batch changed flags or pending revisions: %+v", after)
	}
}

func TestReadRetention(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	protected := []Article{{ID: "unread", Published: 3}, {ID: "starred", Published: 2, Read: true, Starred: true},
		{ID: "pending", Published: 1, URL: "https://example.org/pending"}}
	lib, err := db.Import(ctx, endpoint, "alice", nil, protected)
	check(t, err)
	check(t, db.Activate(lib.ID))
	edit, err := db.Change(lib.ID, "pending", freshrss.Read, true)
	check(t, err)
	protected[2].Read = true
	protected[2].ReaderHTML, protected[2].ReaderText = "<p>Full</p>", "Full"
	check(t, db.SaveReader(ctx, lib.ID, "pending", protected[2].URL, protected[2].ReaderHTML, protected[2].ReaderText))
	items := make([]Article, 1002)
	for i := range items {
		items[i] = Article{ID: strconv.Itoa(i), Published: int64(2000 - i), Read: true}
	}
	check(t, db.Append(ctx, lib.ID, items))
	got, err := db.Restore(ctx)
	check(t, err)
	if !slices.Equal(got.Articles, slices.Concat(items, protected)) {
		t.Fatal("default retention must keep the entire history")
	}
	check(t, db.SetHistoryLimit(ctx, HistoryLimit{Count: 1000}))
	got, err = db.Restore(ctx)
	check(t, err)
	if !slices.Equal(got.Articles, slices.Concat(items[:1000], protected)) {
		t.Fatalf("expected newest 1000 read and three protected articles, got %d articles", len(got.Articles))
	}
	check(t, db.Acknowledge(ctx, lib.ID, edit.Revision))
	got, err = db.Restore(ctx)
	check(t, err)
	if !slices.Equal(got.Articles, slices.Concat(items[:1000], protected[:2])) {
		t.Fatal("acknowledged old read should become eligible for removal")
	}
	if err := db.SaveReader(ctx, lib.ID, "pending", protected[2].URL, "<p>Late</p>", "Late"); err == nil {
		t.Fatal("accepted a response for an evicted article")
	}
}

func TestSharedAppearance(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	alice, err := db.Import(ctx, endpoint, "alice", nil, nil)
	check(t, err)
	check(t, db.Activate(alice.ID))
	// Previous versions wrote the size to both the layout and account view.
	_, err = db.db.Exec(`UPDATE accounts SET view='{"FontSize":11,"Search":"alice"}';
		UPDATE settings SET layout='{"FontSize":16}'`)
	check(t, err)
	got, err := db.Restore(ctx)
	check(t, err)
	if got.View.FontSize != 16 || got.View.Search != "alice" {
		t.Fatalf("did not use last saved layout size: %+v", got.View)
	}
	bob, err := db.Import(ctx, endpoint, "bob", nil, nil)
	check(t, err)
	if bob.View.FontSize != 16 || bob.View.Search != "" {
		t.Fatalf("unexpected second account view: %+v", bob.View)
	}
	want := Appearance{FontFamily: "Serif", FontSize: 17, Theme: "Light", LineSpacing: "Compact", ParagraphSpacing: "Relaxed", ColumnWidth: "Wide"}
	check(t, db.SaveView(bob.ID, View{Appearance: want, Search: "bob"}, true))
	check(t, db.Activate(alice.ID))
	got, err = db.Restore(ctx)
	check(t, err)
	if got.View.Appearance != want || got.View.Search != "alice" {
		t.Fatalf("only appearance should follow account switches: %+v", got.View)
	}
}

func TestDelayedUndo(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	db := openTestDB(t, path)
	items := []Article{{ID: "one", Published: 2}, {ID: "two", Published: 1}}
	lib, err := db.Import(ctx, endpoint, "alice", nil, items)
	check(t, err)
	check(t, db.Activate(lib.ID))
	ids := []string{"one", "two"}
	minDue := time.Now().Add(time.Minute).UnixMilli()
	first, err := db.ChangeMany(ctx, lib.ID, ids, freshrss.Read, true)
	check(t, err)
	if len(first) != 2 || first[0].UploadAt < minDue || first[0].UploadAt > time.Now().Add(time.Minute).UnixMilli() ||
		first[1].UploadAt != first[0].UploadAt {
		t.Fatalf("batch did not get a shared one-minute deadline: %+v", first)
	}
	star, err := db.Change(lib.ID, "one", freshrss.Starred, true)
	check(t, err)
	again, err := db.Change(lib.ID, "two", freshrss.Read, true)
	check(t, err)
	if again != first[1] {
		t.Fatal("duplicate intent changed the deadline or revision")
	}
	check(t, db.Close())
	db = openTestDB(t, path)
	got, err := db.Restore(ctx)
	check(t, err)
	if !slices.Equal(got.Pending, []Edit{first[0], first[1], star}) {
		t.Fatalf("restart changed deadlines or values: %+v", got.Pending)
	}

	// Only the first item has left the client. A wrong account cannot
	// claim the second, and undo must affect only the read flag.
	claimed, err := db.Claim(ctx, lib.ID+1, first[1].Revision)
	check(t, err)
	if claimed {
		t.Fatal("claimed another account's edit")
	}
	for range 2 {
		claimed, err := db.Claim(ctx, lib.ID, first[0].Revision)
		check(t, err)
		if !claimed {
			t.Fatal("could not claim or retry the first edit")
		}
	}
	undo, err := db.ChangeMany(ctx, lib.ID, ids, freshrss.Read, false)
	check(t, err)
	if len(undo) != 2 || undo[0].Revision <= star.Revision || undo[1] != (Edit{ID: "two", Flag: freshrss.Read}) {
		t.Fatalf("expected one corrective write and one cancellation: %+v", undo)
	}
	for _, e := range first {
		claimed, err := db.Claim(ctx, lib.ID, e.Revision)
		check(t, err)
		if claimed {
			t.Fatal("claimed obsolete revision")
		}
	}
	got, err = db.Restore(ctx)
	check(t, err)
	items[0].Starred = true
	if !slices.Equal(got.Pending, []Edit{star, undo[0]}) || !slices.Equal(got.Articles, items) {
		t.Fatalf("unexpected changes after undo: %+v", got)
	}
}

func TestLegacyPendingEdit(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	old, err := sql.Open("sqlite3", path)
	check(t, err)
	_, err = old.Exec(schemaV1+schemaV2+schemaV3+schemaV4+schemaV5+schemaV6+`
		INSERT INTO accounts(id,endpoint,username) VALUES(1,'https://reader.example','alice');
		UPDATE settings SET active=1;
		INSERT INTO articles(account,id,feed_id,feed,title,html,body,url,published,is_read,starred)
			VALUES(1,'one','feed','Space','Orbit','Text','Text','',42,0,1);
		INSERT INTO edits(account,article,flag,value) VALUES(1,'one',?,1);`, freshrss.Starred)
	check(t, err)
	check(t, old.Close())
	db := openTestDB(t, path)
	got, err := db.Restore(ctx)
	check(t, err)
	last := Edit{ID: "one", Flag: freshrss.Starred, Revision: 1, Value: true}
	if !slices.Equal(got.Pending, []Edit{last}) {
		t.Fatalf("legacy edit should be ready immediately: %+v", got.Pending)
	}
	for _, desired := range []bool{false, true, false} {
		next, err := db.Change(got.ID, last.ID, last.Flag, desired)
		check(t, err)
		if next.Revision <= last.Revision || next.Value != desired || next.UploadAt == 0 {
			t.Fatalf("lost corrective edit after uncertain upload: %+v", next)
		}
		last = next
	}
}

func TestRefreshAfterCancellation(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	lib, err := db.Import(ctx, endpoint, "alice", nil, []Article{{ID: "one"}, {ID: "two"}})
	check(t, err)
	read, err := db.Change(lib.ID, "one", freshrss.Read, true)
	check(t, err)
	star, err := db.Change(lib.ID, "two", freshrss.Starred, true)
	check(t, err)
	// The merge has already captured these edits, then undo clears both
	// pending rows before the refresh transaction takes its lock.
	for _, e := range []Edit{read, star} {
		undo, err := db.Change(lib.ID, e.ID, e.Flag, false)
		check(t, err)
		if undo.Revision != 0 {
			t.Fatal("expected cancelled edit")
		}
	}
	stale := []Article{{ID: "one", Published: 2, Read: true, Starred: true}, {ID: "two", Published: 1, Read: true, Starred: true}}
	got, err := db.Refresh(ctx, lib.ID, nil, stale, read, star)
	check(t, err)
	want := []Article{{ID: "one", Published: 2, Starred: true}, {ID: "two", Published: 1, Read: true}}
	if len(got.Pending) != 0 || !slices.Equal(got.Articles, want) {
		t.Fatalf("merge overwrote undo or ignored an unrelated flag: %+v", got)
	}
	got, err = db.Refresh(ctx, lib.ID, nil, stale)
	check(t, err)
	if !slices.Equal(got.Articles, stale) {
		t.Fatal("protection leaked into later refreshes")
	}
}

func TestCancelOnlyUnsentRevisions(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t, filepath.Join(t.TempDir(), "library.db"))
	lib, err := db.Import(ctx, endpoint, "alice", nil, []Article{{ID: "one"}, {ID: "two"}})
	check(t, err)
	check(t, db.Activate(lib.ID))
	edits, err := db.ChangeMany(ctx, lib.ID, []string{"one", "two"}, freshrss.Read, true)
	check(t, err)
	_, err = db.Claim(ctx, lib.ID, edits[0].Revision)
	check(t, err)
	ids := []int64{edits[0].Revision, edits[1].Revision}
	wrong, err := db.CancelUnsent(ctx, lib.ID+1, ids)
	check(t, err)
	if len(wrong) > 0 {
		t.Fatal("canceled another account")
	}
	restored, err := db.CancelUnsent(ctx, lib.ID, ids)
	check(t, err)
	got, err := db.Restore(ctx)
	check(t, err)
	if len(restored) != 1 || restored[0].ID != "two" || restored[0].Value || len(got.Pending) != 1 || got.Pending[0].Cancelable {
		t.Fatal("cancellation affected a claimed revision")
	}
	for _, a := range got.Articles {
		if a.Read != (a.ID == "one") {
			t.Fatal("wrong restored flag")
		}
	}
}
