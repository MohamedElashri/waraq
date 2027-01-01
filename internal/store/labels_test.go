package store

import (
	"path/filepath"
	"reflect"
	"testing"

	"waraq/internal/freshrss"
)

func TestArticleLabelsRestoreForActiveAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	db, err := Open(path)
	check(t, err)
	ctx := t.Context()
	items := []Article{{ID: "one", Title: "One"}}
	first, err := db.Import(ctx, endpoint, "alice", nil, items)
	check(t, err)
	second, err := db.Import(ctx, endpoint, "bob", nil, items)
	check(t, err)
	labels := freshrss.ArticleLabels{"Research": {"one": true}, "Empty": {}}
	check(t, db.SaveArticleLabels(ctx, first.ID, labels))
	check(t, db.Activate(first.ID))
	check(t, db.Close())

	db = openTestDB(t, path)
	got, err := db.Restore(ctx)
	check(t, err)
	if !reflect.DeepEqual(got.Labels, labels) {
		t.Fatalf("restored labels = %v, want %v", got.Labels, labels)
	}
	afterRefresh, err := db.Refresh(ctx, first.ID, nil, items)
	check(t, err)
	if !reflect.DeepEqual(afterRefresh.Labels, labels) {
		t.Fatal("article sync removed the label cache")
	}
	check(t, db.Activate(second.ID))
	got, err = db.Restore(ctx)
	check(t, err)
	if len(got.Labels) != 0 {
		t.Fatal("label cache crossed accounts")
	}
}
