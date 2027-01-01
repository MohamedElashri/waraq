package store

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestSharedWorkspace(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	db := openTestDB(t, path)
	_, err := db.db.Exec(`UPDATE settings SET layout='{"Splitter":"AQI=","Timeline":{"Excerpts":3}}'`)
	check(t, err)
	samples, err := db.Restore(ctx)
	check(t, err)
	if !reflect.DeepEqual(samples.View.Workspace, Workspace{}) || !slices.Equal(samples.View.Splitter, []byte{1, 2}) || samples.View.Timeline.Excerpts != 3 {
		t.Fatalf("unexpected legacy layout: %+v", samples.View)
	}

	want := Workspace{
		Layout: "stacked", Splitters: map[string][]byte{"columns": {1, 2}, "stacked": {3, 4}},
		ToolbarOrder: []string{"star", "read"}, HiddenTools: []string{"read"}, CompactToolbar: true, ToolbarMigrated: true,
		ToolbarWidthPercent: 65, HiddenToolbarControls: []string{},
		SmartFeedOrder: []string{"starred", "all", "today", "unread"}, HiddenSmartFeeds: []string{"today"},
	}
	samples.View.Workspace = want
	check(t, db.SaveView(0, samples.View, false))
	alice, err := db.Import(ctx, endpoint, "alice", nil, nil)
	check(t, err)
	if !reflect.DeepEqual(alice.View.Workspace, want) {
		t.Fatalf("lost sample preferences on sign-in: %+v", alice.View.Workspace)
	}
	check(t, db.Activate(alice.ID))
	alice.View.Search = "orbit"
	alice.View.Workspace.Layout = "columns"
	want.Layout = "columns"
	check(t, db.SaveView(alice.ID, alice.View, true))
	check(t, db.Close())

	db = openTestDB(t, path)
	samples, err = db.Restore(ctx)
	check(t, err)
	if !reflect.DeepEqual(samples.View.Workspace, want) || samples.View.Search != "" || samples.ID != 0 {
		t.Fatalf("incorrect samples after disconnect and restart: %+v", samples.View)
	}
	var raw []byte
	check(t, db.db.QueryRow("SELECT view FROM accounts WHERE id=?", alice.ID).Scan(&raw))
	var fields map[string]json.RawMessage
	check(t, json.Unmarshal(raw, &fields))
	if _, exists := fields["Workspace"]; exists {
		t.Fatal("shared workspace written to private account view")
	}

	bob, err := db.Import(ctx, endpoint, "bob", nil, nil)
	check(t, err)
	if !reflect.DeepEqual(bob.View.Workspace, want) || bob.View.Search != "" {
		t.Fatalf("unexpected second account view: %+v", bob.View)
	}
	bob.View.Workspace = Workspace{}
	check(t, db.SaveView(bob.ID, bob.View, false))
	check(t, db.Activate(alice.ID))
	restored, err := db.Restore(ctx)
	check(t, err)
	if !reflect.DeepEqual(restored.View.Workspace, Workspace{}) || restored.View.Search != "orbit" {
		t.Fatalf("reset kept preferences or lost private search: %+v", restored.View)
	}
}
