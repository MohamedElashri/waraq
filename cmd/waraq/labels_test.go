package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkArticleLabels(t *testing.T) {
	t.Helper()
	const endpoint = "https://example.invalid/api/greader.php"
	const first = "tag:google.com,2005:reader/item/0000000000000001"
	const second = "tag:google.com,2005:reader/item/0000000000000002"
	const label = "user/-/label/Research & notes"
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), endpoint, "reader",
		[]freshrss.Subscription{{ID: "feed/1", Title: "Research", Folder: "News"}},
		[]store.Article{{ID: first, FeedID: "feed/1", Title: "First", Published: 2},
			{ID: second, FeedID: "feed/1", Title: "Second", Published: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}

	var applied atomic.Bool
	var edited atomic.Int32
	transport := testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/tag/list":
			writeResponse(t, w, fmt.Sprintf(`{"tags":[{"id":%q,"type":"tag"},{"id":"user/-/label/News","type":"folder"}]}`, label))
		case "reader/api/0/stream/items/ids":
			if r.URL.Query().Get("s") != label {
				t.Error("asked for an unrelated label stream")
			}
			writeResponse(t, w, `{"itemRefs":[]}`)
		case "reader/api/0/edit-tag":
			if err := r.ParseForm(); err != nil || r.PostForm.Get("T") != "fixture" {
				t.Error("invalid label edit request")
				w.WriteHeader(400)
				return
			}
			switch edited.Add(1) {
			case 1:
				if r.PostForm.Get("a") != label || !slices.Equal(r.PostForm["i"], []string{first, second}) {
					t.Error("expected Apply Label to target the two selected articles")
				}
				applied.Store(true)
			case 2:
				if r.PostForm.Get("r") != label || !slices.Equal(r.PostForm["i"], []string{first}) {
					t.Error("expected Remove Label to target the current article")
				}
			default:
				t.Error("unexpected label change")
			}
			writeResponse(t, w, "OK")
		case "reader/api/0/stream/items/contents":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			categories := `[]`
			if applied.Load() && edited.Load() == 1 {
				categories = fmt.Sprintf(`[%q]`, label)
			}
			var items []string
			for _, id := range r.PostForm["i"] {
				items = append(items, fmt.Sprintf(`{"id":%q,"categories":%s}`, id, categories))
			}
			writeResponse(t, w, `{"items":[`+strings.Join(items, ",")+`]}`)
		default:
			w.WriteHeader(404)
		}
	})
	client, err := freshrss.Login(t.Context(), transport, endpoint, "reader", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	defer s.cancelRequests()
	s.db = db
	s.connected(&session{client: client, initial: lib})
	waitForGUI(t, func() bool { return !s.labels.busy })

	var node *qt.QTreeWidgetItem
	for _, entry := range s.filters {
		if entry.key == "label:Research & notes" {
			node = entry.node
			break
		}
	}
	if node == nil || node.Icon(0).IsNull() {
		t.Fatal("empty FreshRSS label is missing from the sidebar")
	}
	menuWithTitle := func(parent *qt.QMenu, title string) *qt.QMenu {
		t.Helper()
		for _, child := range parent.Children() {
			if child.Inherits("QMenu") {
				menu := qt.UnsafeNewQMenu(child.UnsafePointer())
				if menu.Title() == title {
					return menu
				}
			}
		}
		t.Fatalf("missing %s menu", title)
		return nil
	}
	trigger := func(parent *qt.QMenu, verb string) {
		t.Helper()
		root := menuWithTitle(parent, "Labels")
		pos := qt.NewQPoint()
		defer pos.Delete()
		root.Popup(pos)
		menu := menuWithTitle(root, verb)
		actions := menu.Actions()
		if len(actions) != 1 || actions[0].Text() != "Research && notes" {
			t.Fatalf("missing %s action for Research & notes", verb)
		}
		actions[0].Trigger()
		root.Hide()
		waitForGUI(t, func() bool { return !s.labels.busy })
	}
	s.list.SelectAll()
	trigger(s.bulk.menu, "Apply Label")
	if node.Text(1) != "2" {
		t.Fatal("bulk label change did not update the unread count")
	}
	s.tree.SetCurrentItem(node)
	s.selectRow(0)
	trigger(s.articleMenu, "Remove Label")
	if node.Text(1) != "1" || s.filters[s.active].match(&s.items[0]) || !s.filters[s.active].match(&s.items[1]) {
		t.Fatal("the current label filter did not reflect the confirmed removal")
	}
	cached, err := db.Restore(t.Context())
	if err != nil || cached.Labels["Research & notes"][first] || !cached.Labels["Research & notes"][second] {
		t.Fatalf("restored label membership = %v, %v", cached.Labels, err)
	}
}
