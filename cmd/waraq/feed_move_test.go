package main

import (
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkFeedMove(t *testing.T) {
	t.Helper()
	const endpoint = "https://example.invalid/api/greader.php"
	const sourceID = "feed/1"
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), endpoint, "reader", []freshrss.Subscription{
		{ID: sourceID, Title: "Morning news", Folder: "News"},
		{ID: "feed/2", Title: "Research notes", Folder: "Reading"},
	}, []store.Article{{ID: "entry", FeedID: sourceID, Title: "Cached article"}})
	if err != nil {
		t.Fatal(err)
	}
	var moved atomic.Bool
	transport := testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/tag/list":
			writeResponse(t, w, `{"tags":[]}`)
		case "reader/api/0/subscription/edit":
			if r.FormValue("ac") != "edit" || r.FormValue("s") != sourceID || r.FormValue("a") != "user/-/label/Reading" {
				t.Error("move must use the existing subscription edit and selected folder")
			}
			moved.Store(true)
			writeResponse(t, w, "OK")
		case "reader/api/0/subscription/list":
			folder := "News"
			if moved.Load() {
				folder = "Reading"
			}
			writeResponse(t, w, `{"subscriptions":[{"id":"feed/1","title":"Morning news","categories":[{"label":"`+folder+`"}]},{"id":"feed/2","title":"Research notes","categories":[{"label":"Reading"}]}]}`)
		case "reader/api/0/stream/contents/reading-list":
			writeResponse(t, w, `{"items":[{"id":"entry","title":"Cached article","origin":{"streamId":"feed/1"},"categories":[]}]}`)
		case "reader/api/0/stream/items/ids":
			writeResponse(t, w, `{"itemRefs":[]}`)
		default:
			t.Errorf("unexpected move test request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	client, err := freshrss.Login(t.Context(), transport, endpoint, "reader", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	s.connected(&session{client: client, initial: lib})
	s.goToScope("feed:" + sourceID)
	key := s.filters[s.active].key
	menu := qt.NewQMenu(s.QWidget)
	destinations := s.feedMoveMenu(menu, key).Actions()
	if len(destinations) != 3 || destinations[1].IsEnabled() || destinations[2].Text() != "Reading" {
		t.Fatal("move menu must list other folders and disable the current one")
	}
	destinations[2].Trigger()
	if current, _ := s.subscriptionForKey(key); current.Folder != "News" || s.libraryKey(s.tree.CurrentItem().Parent()) != "folder:News" {
		t.Fatal("feed moved before FreshRSS confirmed the change")
	}
	waitForGUI(t, func() bool {
		current, _ := s.subscriptionForKey(key)
		return current.Folder == "Reading" && s.session.syncing == nil && !s.labels.busy
	})
	if !moved.Load() || s.libraryKey(s.tree.CurrentItem().Parent()) != "folder:Reading" || s.current.id != "entry" {
		t.Fatal("confirmed folder move should preserve the selected feed and article")
	}
	s.Close()
}
