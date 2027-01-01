package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkSync(t *testing.T) {
	checkSubscriptionRefresh(t)
	checkReadingPreferences(t)
	const prefix = "tag:google.com,2005:reader/item/000000000000000"
	const first = prefix + "1"
	const second = prefix + "2"
	const old = prefix + "3"
	const missing = prefix + "4"
	const arrival = prefix + "5"
	const endpoint = "https://example.invalid/api/greader.php"
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	content := strings.Repeat("<p>Long article.</p>", 80)
	lib, err := db.Import(t.Context(), endpoint, "reader", nil, []store.Article{
		{ID: first, Title: "First", Published: 4},
		{ID: second, Title: "Second", HTML: content, Published: 3},
		{ID: old, Title: "Older", Published: 2, Starred: true},
		{ID: missing, Title: "Removed", Published: 1, Starred: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Activate(lib.ID); err != nil {
		t.Fatal(err)
	}

	stalled, release := make(chan struct{}), make(chan struct{})
	started, cancelled := make(chan struct{}), make(chan struct{})
	edits := make(chan string, 5)
	ack := make(chan struct{})
	var attempt atomic.Int32
	transport := testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/subscription/list":
			switch attempt.Add(1) {
			case 3:
				w.WriteHeader(http.StatusUnauthorized)
				return
			case 4:
				close(started)
				<-r.Context().Done()
				close(cancelled)
				return
			}
			writeResponse(t, w, `{"subscriptions":[{"id":"f","title":"Feed"}]}`)
		case "reader/api/0/stream/contents/reading-list":
			if r.URL.Query().Get("c") == "" {
				writeResponse(t, w, fmt.Sprintf(`{"items":[{"id":%q,"title":"Arrival","published":5,"categories":[]}],"continuation":"42"}`, arrival))
			} else {
				writeResponse(t, w, fmt.Sprintf(`{"items":[{"id":%q,"title":"First","published":4,"categories":[]},{"id":%q,"title":"Second","published":3,"summary":{"content":%q},"categories":[%q]}]}`, first, second, content, freshrss.Starred))
			}
		case "reader/api/0/stream/items/ids":
			if r.URL.Query().Get("s") == freshrss.Starred {
				writeResponse(t, w, `{"itemRefs":[]}`)
			} else if r.URL.Query().Get("c") == "" {
				writeResponse(t, w, `{"itemRefs":[{"id":"1"}],"continuation":"17"}`)
			} else if attempt.Load() == 1 {
				w.WriteHeader(503)
			} else {
				close(stalled)
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				writeResponse(t, w, `{"itemRefs":[{"id":"2"}]}`)
			}
		case "reader/api/0/stream/items/contents":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if len(r.PostForm["i"]) != 2 {
				w.WriteHeader(400)
				return
			}
			// One disappeared item has no authoritative flags.
			writeResponse(t, w, fmt.Sprintf(`{"items":[{"id":%q,"title":"Older","published":2,"categories":[%q]}]}`, old, freshrss.Read))
		case "reader/api/0/edit-tag":
			edits <- r.FormValue("i")
			select {
			case <-ack:
			case <-r.Context().Done():
				return
			}
			writeResponse(t, w, "OK")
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
	s.db = db
	s.Show()
	const priorSync = 1000000000
	lib.View.LastSync = priorSync
	s.connected(&session{client: client, initial: lib})
	c := s.session
	c.fullHead = first
	if !s.syncTimer.IsActive() || s.syncTimer.Interval() != 900000 {
		t.Fatal("missing 15 minute sync timer")
	}
	s.applySyncPreferences(30, 4)
	if s.syncTimer.Interval() != 1800000 || s.notificationMin != 4 {
		t.Fatal("custom refresh interval or notification minimum was not applied")
	}
	s.syncTimer.SetSingleShot(true)
	s.syncTimer.Start(5)
	waitForGUI(t, func() bool { return c.syncFailure != nil })
	saved, err := db.Restore(t.Context())
	if err != nil || len(saved.Articles) != 4 || len(saved.Subscriptions) != 0 || len(s.items) != 4 || s.syncButton.Text() != "Retry sync" || !s.syncButton.IsEnabled() {
		t.Fatal("failed second page must leave the entire library intact and allow retry")
	}
	if c.lastSync != priorSync || !strings.Contains(s.syncButton.ToolTip(), "Cached articles are available.") ||
		!strings.Contains(s.syncButton.AccessibleDescription(), s.lastSuccessfulSync()) {
		t.Fatal("a failed sync should retain the timestamp and expose cached reading")
	}
	s.applySyncPreferences(manualSync, 4)
	s.periodicRefresh()
	if c.syncing != nil || !s.syncButton.IsEnabled() {
		t.Fatal("manual-only refresh must suspend periodic sync and allow manual retry")
	}
	s.star.Click()
	s.syncButton.Click()
	waitForGUI(t, func() bool {
		select {
		case <-stalled:
			return true
		default:
			return false
		}
	})
	s.syncNow()
	if len(edits) != 0 || !s.uploadTimer.IsActive() || len(c.pending) != 1 {
		t.Fatal("manual refresh bypassed the upload delay")
	}
	expireUploads(s)
	key := qt.NewQKeyEvent(qt.QEvent__KeyPress, int(qt.Key_J), qt.NoModifier)
	defer key.Delete()
	qt.QCoreApplication_SendEvent(s.list.QObject, key.QEvent)
	waitForGUI(t, func() bool { return len(edits) == 1 })
	if s.current.read || len(c.pending) != 1 {
		t.Fatal("navigation marked the new article read")
	}
	s.read.Click()
	s.read.Click()
	s.read.Click()
	s.view.VerticalScrollBar().SetValue(180)
	if s.current.id != second || !s.current.read || len(c.pending) != 2 || len(c.syncing.edits) != 4 || !s.items[0].starred || !strings.Contains(s.view.ToPlainText(), "Long article.") || s.view.VerticalScrollBar().Value() != 180 {
		t.Fatal("stalled sync or acknowledgement blocked navigation or local edits")
	}
	close(ack)
	waitForGUI(t, func() bool { return !c.busy })
	if len(edits) != 1 || len(c.pending) != 1 || !s.uploadTimer.IsActive() {
		t.Fatal("newer edits must get their own full minute")
	}
	expireUploads(s)
	waitForGUI(t, func() bool { return len(c.pending) == 0 })
	if c.lastSync != priorSync {
		t.Fatal("uploading pending flags should preserve the last article sync")
	}
	if len(edits) != 2 || <-edits != first || <-edits != second || c.syncing == nil {
		t.Fatal("edits were blocked by the stalled refresh")
	}
	close(release)
	waitForGUI(t, func() bool { return c.syncing == nil })
	saved, err = db.Restore(t.Context())
	if err != nil || c.syncFailure != nil || attempt.Load() != 2 || len(saved.Pending) != 0 || len(saved.Articles) != 5 || len(s.items) != 5 || s.items[0].id != arrival || c.fullHead != first {
		t.Fatalf("sync retry did not reconcile articles: %v, %v", err, c.syncFailure)
	}
	if c.lastSync <= priorSync || !strings.Contains(s.syncButton.ToolTip(), s.lastSuccessfulSync()) {
		t.Fatal("a completed article sync should update the timestamp on the sync control")
	}
	if !saved.Articles[1].Starred || s.current.id != second || !s.current.read || !s.current.starred || !saved.Articles[2].Read || !saved.Articles[2].Starred || s.view.VerticalScrollBar().Value() != 180 {
		t.Fatal("stale refresh overwrote an acknowledged edit, lost the other flag or moved the reader")
	}
	if !saved.Articles[3].Read || saved.Articles[3].Starred || saved.Articles[4].Read || !saved.Articles[4].Starred {
		t.Fatal("older article flags should change only on authoritative evidence")
	}
	// An expired session must wait for explicit sign-in. A retry in
	// progress when disconnecting must never repopulate the sample view.
	s.syncButton.Click()
	waitForGUI(t, func() bool { return c.syncing == nil })
	if s.refresh.Text() != "Sign in again" || !s.refresh.IsEnabled() || s.signIn.IsVisible() || s.current.id != second {
		t.Fatal("expiry interrupted reading or omitted sign-in action")
	}
	s.transport = transport
	s.refresh.Click()
	s.signIn.password.SetText("fixture")
	s.signIn.submit.Click()
	waitForGUI(t, func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	})
	s.account.Click()
	waitForGUI(t, func() bool {
		select {
		case <-cancelled:
			return true
		default:
			return false
		}
	})
	if s.session != nil || s.current != nil || len(s.items) != 0 || s.IsVisible() || !s.signIn.demo.IsVisible() {
		t.Fatal("cancelled sync reopened the disconnected library")
	}
	if s.syncButton.IsVisible() || s.syncTimer.IsActive() || s.syncMinutes != 0 || s.notificationMin != 0 {
		t.Fatal("disconnect retained the previous account's sync state")
	}
	s.Close()
}

func checkSubscriptionRefresh(t *testing.T) {
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Show()
	lib := store.Library{View: store.View{Scope: "feed:12"}}
	for i := range 40 {
		id := fmt.Sprint(i)
		lib.Subscriptions = append(lib.Subscriptions, freshrss.Subscription{ID: id, Title: "Feed " + id, Folder: "Folder " + id})
	}
	s.connected(&session{initial: lib})
	folder := func(name string) *qt.QTreeWidgetItem {
		t.Helper()
		for _, f := range s.filters {
			if f.key == "folder:"+name {
				return f.node
			}
		}
		t.Fatalf("missing folder %q", name)
		return nil
	}
	folder("Folder 9").SetExpanded(false)
	s.tree.ScrollToItem2(folder("Folder 8"), qt.QAbstractItemView__PositionAtTop)
	qt.QCoreApplication_ProcessEvents()
	if top := s.tree.ItemAt2(0, 0); top == nil || top.Text(0) != "Folder 8" {
		t.Fatal("could not scroll to the test folder")
	}
	lib.Subscriptions = append([]freshrss.Subscription{{ID: "new", Title: "New feed", Folder: "New"}}, lib.Subscriptions...)
	s.session.syncing = &refresh{flagsOnly: true}
	s.finishSync(lib, nil)
	if s.session.lastSync != 0 {
		t.Fatal("a flag-only refresh should preserve the last article sync")
	}
	qt.QCoreApplication_ProcessEvents()
	if folder("Folder 9").IsExpanded() || !folder("New").IsExpanded() {
		t.Fatal("refresh lost collapsed folders or hid the new feed")
	}
	if selected := s.tree.CurrentItem(); selected == nil || selected.Text(0) != "Feed 12" || s.filters[s.active].key != "feed:12" {
		t.Fatal("refresh changed the selected feed")
	}
	if top := s.tree.ItemAt2(0, 0); top == nil || top.Text(0) != "Folder 8" {
		t.Fatal("refresh moved the sidebar away from the visible folder")
	}
	s.Close()
}

func TestArrivalCount(t *testing.T) {
	items := []article{{id: "seen", feedID: "feed/1", published: time.Unix(5, 0)}}
	rows := []store.Article{
		{ID: "seen", FeedID: "feed/1", Published: 5}, {ID: "new", FeedID: "feed/1", Published: 6},
		{ID: "backfill", FeedID: "feed/1", Published: 2}, {ID: "already read", FeedID: "feed/1", Published: 6, Read: true},
		{ID: "new feed", FeedID: "feed/2", Published: 7},
	}
	if notificationArrivalCount(items, rows, nil, 0) != 1 || notificationArrivalCount(nil, rows, nil, 0) != 0 {
		t.Fatal("counted an old, read or previously cached article")
	}
	if notificationArrivalCount(items, rows, nil, 2) != 0 {
		t.Fatal("count below the notification minimum")
	}
	rows = append(rows, store.Article{ID: "another arrival", FeedID: "feed/1", Published: 7})
	if notificationArrivalCount(items, rows, nil, 2) != 2 {
		t.Fatal("count equal to the notification minimum should notify")
	}
	items = append(items, article{id: "seen other", feedID: "feed/2", published: time.Unix(5, 0)})
	muted := map[string]bool{"feed/1": true}
	if notificationArrivalCount(items, rows, muted, 1) != 1 || notificationArrivalCount(items, rows, muted, 2) != 0 {
		t.Fatal("muted arrivals should not contribute to notification counts or thresholds")
	}
}

func checkReadingPreferences(t *testing.T) {
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	if s.notify.IsChecked() || !s.readOnLeave.IsChecked() {
		t.Fatal("reading defaults changed")
	}
	s.readingPreferences(store.View{ManualRead: true, Notify: true}, true)
	s.selectRow(0)
	if s.current.read || s.currentVisit() == nil || !s.notify.IsChecked() {
		t.Fatal("manual reading mode changed flags or lost history")
	}
	s.selectRow(1)
	if s.items[0].read || s.current.read {
		t.Fatal("manual mode marked a story on navigation")
	}
	s.read.Click()
	if !s.current.read {
		t.Fatal("manual mark read unavailable")
	}
	s.readOnLeave.Trigger()
	s.selectRow(0)
	s.read.Click()
	s.read.Click()
	s.openPreview()
	s.selectRow(2)
	if s.items[0].read {
		t.Fatal("explicit Mark Unread was overwritten on departure")
	}
	s.readOnLeave.Trigger()
	s.selectRow(1)
	if s.items[2].read {
		t.Fatal("switching to manual mode did not cancel the automatic read")
	}
	s.readingPreferences(store.View{}, false)
	if s.notify.IsChecked() || s.notify.IsEnabled() || !s.readOnLeave.IsChecked() {
		t.Fatal("account preferences leaked")
	}
	s.Close()
}
