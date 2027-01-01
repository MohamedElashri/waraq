package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"waraq/internal/freshrss"
)

func TestCacheUsageAndCompactPreserveLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	db := openTestDB(t, path)
	ctx := t.Context()
	const articleHTML = "<p>\u00e9</p>"
	const articleText = "\u00e9"
	const readerHTML = "<p>\u03b1</p>"
	const readerText = "\u03b1"
	const articleURL = "https://example.test/one"
	const imageURL = "https://example.test/image"
	feeds := []freshrss.Subscription{{ID: "feed/2", Title: "Second"}, {ID: "feed/1", Title: "First"}}
	lib, err := db.Import(ctx, endpoint, "alice", feeds, []Article{
		{ID: "one", FeedID: "feed/2", HTML: articleHTML, Text: articleText, URL: articleURL},
	})
	check(t, err)
	other, err := db.Import(ctx, endpoint, "bob", nil, []Article{{ID: "two", HTML: "Other"}})
	check(t, err)
	check(t, db.Activate(lib.ID))
	check(t, db.SaveReader(ctx, lib.ID, "one", articleURL, readerHTML, readerText))
	check(t, db.SaveArticleLabels(ctx, lib.ID, freshrss.ArticleLabels{"Reading": {"one": true}}))
	check(t, db.SaveView(lib.ID, View{Scope: "label:Reading", Article: "one", Scroll: 3}, false))
	check(t, db.SetReadLater(lib.ID, "one", true))
	_, err = db.Change(lib.ID, "one", freshrss.Starred, true)
	check(t, err)
	check(t, db.SetImageFeed(lib.ID, "feed/2", true))
	check(t, db.SetReaderFeed(lib.ID, "feed/2", true))
	check(t, db.SaveImage(ctx, lib.ID, imageURL, []byte(strings.Repeat("x", 1<<20))))
	check(t, db.ClearImages(ctx))
	check(t, db.SaveImage(ctx, other.ID, imageURL, []byte("hello")))

	before, err := db.CacheUsage(ctx)
	check(t, err)
	if before.ArticleBytes != int64(len(articleHTML)+len(articleText)+len("Other")) ||
		before.ReaderBytes != int64(len(readerHTML)+len(readerText)) || before.ImageBytes != 5 {
		t.Fatalf("unexpected cache usage: %+v", before)
	}
	var physical int64
	for _, file := range []string{path, path + "-wal", path + "-shm"} {
		info, err := os.Stat(file)
		check(t, err)
		physical += info.Size()
	}
	if before.DatabaseBytes != physical {
		t.Fatalf("database footprint = %d bytes, want %d", before.DatabaseBytes, physical)
	}
	original, err := db.Restore(ctx)
	check(t, err)
	check(t, db.Compact(ctx))
	after, err := db.CacheUsage(ctx)
	check(t, err)
	if after.DatabaseBytes >= before.DatabaseBytes ||
		after.ArticleBytes != before.ArticleBytes || after.ReaderBytes != before.ReaderBytes || after.ImageBytes != before.ImageBytes {
		t.Fatalf("unexpected compaction result: before %+v, after %+v", before, after)
	}
	wal, err := os.Stat(path + "-wal")
	check(t, err)
	if wal.Size() != 0 {
		t.Fatal("compaction left the WAL populated")
	}
	restored, err := db.Restore(ctx)
	check(t, err)
	if !reflect.DeepEqual(original, restored) || restored.ID != lib.ID {
		t.Fatal("compaction changed the active library")
	}
	image, err := db.Image(ctx, other.ID, imageURL)
	check(t, err)
	if string(image) != "hello" {
		t.Fatal("compaction lost another account's cached image")
	}
}

func TestCompactWaitsSafelyForExclusiveDatabaseAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	db := openTestDB(t, path)
	ctx := t.Context()
	lib, err := db.Import(ctx, endpoint, "alice", nil, []Article{{ID: "one"}})
	check(t, err)

	reader, err := sql.Open("sqlite3", path)
	check(t, err)
	defer func() { check(t, reader.Close()) }()
	tx, err := reader.BeginTx(ctx, nil)
	check(t, err)
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			t.Error(err)
		}
	}()
	var count int
	check(t, tx.QueryRowContext(ctx, "SELECT count(*) FROM articles").Scan(&count))
	check(t, db.Append(ctx, lib.ID, []Article{{ID: "two"}}))
	if err := db.Compact(ctx); !errors.Is(err, ErrStorageBusy) {
		t.Fatalf("compaction with a live SQLite reader = %v, want %v", err, ErrStorageBusy)
	}
	check(t, tx.Rollback())
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := db.Compact(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled compaction = %v", err)
	}
	check(t, db.Compact(ctx))
	check(t, db.db.QueryRowContext(ctx, "SELECT count(*) FROM articles").Scan(&count))
	if count != 2 {
		t.Fatalf("row count after retry = %d, want 2", count)
	}
}
