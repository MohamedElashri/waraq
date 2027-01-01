package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkHistoryDownload(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	s.showLibrary(store.Library{})
	const prefix = "tag:google.com,2005:reader/item/000000000000000"
	read := func(id int, published int64) string {
		return fmt.Sprintf(`{"id":"%s%d","title":"Entry %d","published":%d,"categories":[%q]}`, prefix, id, id, published, freshrss.Read)
	}
	now := time.Now()
	first, second, third := read(1, now.Unix()), read(2, now.AddDate(0, 0, -1).Unix()), read(3, now.AddDate(0, 0, -7).Unix())
	calls := make(chan string, 16)
	flagChecks := make(chan struct{}, 16)
	s.transport = testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/subscription/list":
			writeResponse(t, w, `{"subscriptions":[]}`)
		case "reader/api/0/stream/contents/reading-list":
			q := r.URL.Query()
			calls <- q.Encode()
			switch {
			case q.Get("ot") != "":
				// A backdated item modified today must still be trimmed.
				writeResponse(t, w, `{"items":[`+first+","+second+","+third+`]}`)
			case q.Get("c") == "":
				writeResponse(t, w, `{"items":[`+first+`],"continuation":"42"}`)
			case q.Get("c") == "42":
				writeResponse(t, w, `{"items":[`+second+`],"continuation":"41"}`)
			case q.Get("c") == "41":
				writeResponse(t, w, `{"items":[`+third+`]}`)
			default:
				w.WriteHeader(400)
			}
		case "reader/api/0/stream/items/ids":
			flagChecks <- struct{}{}
			if r.URL.Query().Get("s") == freshrss.Starred {
				writeResponse(t, w, `{"itemRefs":[{"id":"5"}]}`)
			} else {
				writeResponse(t, w, `{"itemRefs":[{"id":"4"}]}`)
			}
		case "reader/api/0/stream/items/contents":
			writeResponse(t, w, fmt.Sprintf(`{"items":[{"id":"%s4","published":2,"categories":[]},{"id":"%s5","published":1,"categories":[%q,%q]}]}`, prefix, prefix, freshrss.Read, freshrss.Starred))
		default:
			w.WriteHeader(404)
		}
	})
	check := func(want int, requests ...string) {
		t.Helper()
		waitForGUI(t, func() bool {
			c := s.session
			return c != nil && !c.busy && c.download == nil && c.syncing == nil
		})
		if len(calls) != len(requests) || len(s.items) != want || s.session.syncFailure != nil {
			t.Fatalf("got %d requests, %d articles, sync error %v", len(calls), len(s.items), s.session.syncFailure)
		}
		for _, req := range requests {
			if got := <-calls; got != req {
				t.Fatalf("got query %q, want %q", got, req)
			}
		}
	}
	apply := func(limit store.HistoryLimit) {
		t.Helper()
		if err := s.applyHistoryLimit(limit); err != nil {
			t.Fatal(err)
		}
	}
	d := s.signIn
	key := func(k qt.Key) {
		t.Helper()
		w := qt.QApplication_FocusWidget()
		if w == nil {
			t.Fatal("missing history dialog focus")
		}
		e := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(k), qt.NoModifier)
		defer e.Delete()
		qt.QCoreApplication_SendEvent(w.QObject, e.QEvent)
		qt.QCoreApplication_ProcessEvents()
	}
	d.history.Click()
	qt.QCoreApplication_ProcessEvents()
	key(qt.Key_Down)
	key(qt.Key_Tab)
	spin := qt.QApplication_FocusWidget()
	if spin == nil || spin.AccessibleName() != "History limit" || spin.Height() < spin.MinimumSizeHint().Height() {
		t.Fatal("count option did not reveal a usable history limit")
	}
	qt.UnsafeNewQSpinBox(spin.UnsafePointer()).SetValue(1)
	key(qt.Key_Return)
	if s.historyLimit.Count != 1 || !d.IsVisible() {
		t.Fatal("sign-in history dialog did not save the requested count")
	}
	d.address.SetText("https://example.invalid")
	d.user.SetText("reader")
	d.password.SetText("fixture")
	d.submit.Click()
	check(3, "n=1")
	if s.items[0].id != prefix+"1" || s.items[1].read || !s.items[2].starred {
		t.Fatal("limited history did not include unread and starred items")
	}
	apply(store.HistoryLimit{Days: 2})
	check(4, "n=100&ot="+strconv.FormatInt(s.historyLimit.Cutoff(now), 10))
	before := len(flagChecks)
	apply(store.HistoryLimit{})
	check(5, "n=100", "c=42&n=100", "c=41&n=100")
	if len(flagChecks) != before+2 {
		t.Fatal("switching to full history skipped read or star reconciliation")
	}
	if s.current.id != prefix+"1" || s.session.fullHead != prefix+"1" {
		t.Fatal("automatic paging lost the open article or completion marker")
	}
	apply(store.HistoryLimit{Count: 2})
	check(4, "n=2", "c=42&it=user%2F-%2Fstate%2Fcom.google%2Fread&n=1&xt=user%2F-%2Fstate%2Fcom.google%2Fstarred")
	if !s.Close() {
		t.Fatal("could not save limited history")
	}
	lib, err := db.Restore(t.Context())
	if err != nil || len(lib.Articles) != 4 || lib.View.History.Count != 2 || lib.View.FullHistoryHead != "" {
		t.Fatalf("wrong offline history: %d articles, %v", len(lib.Articles), err)
	}
}

func TestDownloadRejectsNoProgress(t *testing.T) {
	for _, response := range []string{
		`{"items":[{"id":"3","categories":[]}],"continuation":"one"}`,
		`{"items":[{"id":"1","categories":[]}],"continuation":"three"}`,
		`{"items":[],"continuation":"three"}`,
	} {
		client, err := freshrss.Login(t.Context(), testTransport(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/ClientLogin"):
				writeResponse(t, w, "Auth=fixture")
			case strings.HasSuffix(r.URL.Path, "/token"):
				writeResponse(t, w, "fixture")
			default:
				writeResponse(t, w, response)
			}
		}), "https://example.invalid", "reader", "fixture")
		if err != nil {
			t.Fatal(err)
		}
		d := newDownload(store.HistoryLimit{})
		d.advance(page{items: []store.Article{{ID: "1"}}, next: "one"})
		d.advance(page{items: []store.Article{{ID: "2"}}, next: "two"})
		if _, err := d.fetch(t.Context(), client); err == nil || d.next != "two" {
			t.Fatal("accepted stalled history or lost the retry cursor")
		}
	}
}

func checkReconnectFlags(t *testing.T) {
	const head = "tag:google.com,2005:reader/item/0000000000000001"
	const old = "tag:google.com,2005:reader/item/0000000000000002"
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), "https://example.invalid/api/greader.php", "reader", nil, []store.Article{
		{ID: head, Title: "Latest", Published: 2}, {ID: old, Title: "Older", Published: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	lib.View.FullHistoryHead = head
	lib.View.Article = old
	if err = db.SaveView(lib.ID, lib.View, false); err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	s.transport = testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/subscription/list":
			writeResponse(t, w, `{"subscriptions":[]}`)
		case "reader/api/0/tag/list":
			writeResponse(t, w, `{"tags":[]}`)
		case "reader/api/0/stream/contents/reading-list":
			writeResponse(t, w, fmt.Sprintf(`{"items":[{"id":%q,"published":2,"title":"Latest","categories":[]}],"continuation":"older"}`, head))
		case "reader/api/0/stream/items/ids":
			if r.URL.Query().Get("s") == freshrss.Starred {
				writeResponse(t, w, `{"itemRefs":[{"id":"2"}]}`)
			} else {
				writeResponse(t, w, `{"itemRefs":[{"id":"1"},{"id":"2"}]}`)
			}
		case "reader/api/0/stream/items/contents":
			writeResponse(t, w, fmt.Sprintf(`{"items":[{"id":%q,"published":1,"title":"Older","categories":[%q]}]}`, old, freshrss.Starred))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	s.showLibrary(lib)
	s.read.Click()
	deadline := s.session.pending[0].UploadAt
	s.search.SetText("Older")
	s.openArticleFind()
	s.find.entry.SetText("Older")
	s.refresh.Click()
	s.signIn.password.SetText("fixture")
	s.signIn.submit.Click()
	waitForGUI(t, func() bool {
		c := s.session
		return c.client != nil && !c.busy && c.download == nil && c.syncing == nil
	})
	if !s.find.bar.IsVisible() || s.find.entry.Text() != "Older" || s.search.Text() != "Older" {
		t.Fatal("reconnect reset search or find")
	}
	saved, err := db.Restore(t.Context())
	if err != nil || s.session.syncFailure != nil || s.current.id != old || !s.current.read || !s.current.starred || len(saved.Pending) != 1 || saved.Pending[0].UploadAt != deadline || !saved.Articles[1].Starred || !saved.Articles[1].Read {
		t.Fatal("reconnect failed to merge the remote star with a delayed local read")
	}
	s.Close()
}
