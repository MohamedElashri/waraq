package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	qt "github.com/mappu/miqt/qt6"
	"github.com/zalando/go-keyring"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

// Run the sign-in flow without a network listener or desktop keyring.
type testTransport func(http.ResponseWriter, *http.Request)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	f(w, req)
	if req.Body != nil {
		if err := req.Body.Close(); err != nil {
			return nil, err
		}
	}
	return w.Result(), nil
}

func checkConnection(t *testing.T) {
	keyring.MockInit()
	defer keyring.MockRestore()
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	s.db = db
	s.Show()
	d := s.signIn
	wait := func(done func() bool) { t.Helper(); waitForGUI(t, done) }
	// Collect operations via a channel so assertions stay on the test thread.
	edits := make(chan string, 10)
	older := make(chan string, 2)
	s.transport = testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/rss/api/greader.php/") {
		case "accounts/ClientLogin":
			if r.FormValue("Passwd") != "fixture" {
				w.WriteHeader(401)
				return
			}
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "test")
		case "reader/api/0/subscription/list":
			writeResponse(t, w, `{"subscriptions":[{"id":"feed/1","title":"Journal","categories":[{"label":"Science"}]},{"id":"feed/2","title":"Journal","categories":[{"label":"Science"}]}]}`)
		case "reader/api/0/stream/contents/reading-list":
			if r.URL.Query().Get("c") == "" {
				writeResponse(t, w, `{"items":[{"id":"1","title":"Orbit","author":"A. Orbit <b>News</b>","origin":{"streamId":"feed/1"},"summary":{"content":"<p>First</p>"}}],"continuation":"42"}`)
			} else {
				older <- r.URL.Query().Get("c")
				if len(older) == 1 {
					w.WriteHeader(503)
					return
				}
				writeResponse(t, w, `{"items":[{"id":"1","title":"Duplicate"},{"id":"2","title":"Sky","origin":{"streamId":"feed/1"}}]}`)
			}
		case "reader/api/0/stream/items/ids":
			writeResponse(t, w, `{"itemRefs":[]}`)
		case "reader/api/0/stream/items/contents":
			writeResponse(t, w, `{"items":[]}`)
		case "reader/api/0/edit-tag":
			edits <- r.FormValue("i") + ":" + r.FormValue("a") + ":" + r.FormValue("r")
			switch len(edits) {
			case 1:
				w.WriteHeader(503)
			case 3:
				w.WriteHeader(401)
			default:
				writeResponse(t, w, "OK")
			}
		default:
			w.WriteHeader(404)
		}
	})
	s.account.Click()
	d.address.SetText("https://example.invalid/rss")
	d.user.SetText("reader")
	d.password.SetText("wrong")
	d.submit.Click()
	wait(d.submit.IsEnabled)
	if s.session != nil || d.password.Text() != "" || !strings.Contains(d.message.Text(), "Sign-in failed") {
		t.Fatal("expected a safe sign-in error")
	}
	d.password.SetText("fixture")
	d.remember.SetChecked(true)
	d.submit.Click()
	wait(func() bool { return s.session != nil })
	c := s.session
	if d.password.Text() != "" || s.current.name != "Orbit" || s.current.read || len(c.pending) != 0 || s.current.folder != "Science" || s.current.text != "First" {
		t.Fatal("unexpected preview after sign-in")
	}
	if !strings.Contains(s.view.ToPlainText(), "By A. Orbit <b>News</b>") {
		t.Fatal("missing or unescaped author in FreshRSS preview")
	}
	s.tree.SetCurrentItem(s.filters[len(s.filters)-1].node)
	if s.current != nil {
		t.Fatal("empty subscription matched a different feed with the same title")
	}
	s.tree.SetCurrentItem(s.filters[0].node)
	checkRefreshTip := func(want string) {
		t.Helper()
		if got := s.refresh.ToolTip(); got != want {
			t.Fatalf("refresh tooltip = %q, want %q", got, want)
		}
	}
	wait(func() bool { return c.historyFailed() })
	checkRefreshTip("Retry downloading articles (Ctrl+R)")
	if s.refresh.Text() != "Retry" || len(s.items) != 1 || c.download.next != "42" {
		t.Fatal("page failure lost its continuation or articles")
	}
	s.refresh.Click()
	wait(func() bool { return !c.busy })
	checkRefreshTip("Reconnect or retry (Ctrl+R)")
	if len(older) != 2 || <-older != "42" || <-older != "42" {
		t.Fatal("page retry did not reuse the continuation")
	}
	if len(s.items) != 2 || s.current.name != "Orbit" || s.current.read || s.refresh.IsEnabled() || c.fullHead != "1" {
		t.Fatal("overlapping pages duplicated or overwrote the current article")
	}
	if c.lastSync <= 0 {
		t.Fatal("a completed history fetch should record the last article sync")
	}

	s.list.ItemClicked(s.list.CurrentItem())
	if s.current.read || len(c.pending) != 0 || s.uploadTimer.IsActive() {
		t.Fatal("reading started an upload")
	}
	s.goToScope("feed:feed/1")
	if !s.current.read || len(c.pending) != 1 || !s.uploadTimer.IsActive() || s.uploadTimer.Interval() < 59000 || len(edits) != 0 {
		t.Fatal("leaving should save immediately and allow a minute to reverse the change")
	}
	s.star.Click()
	s.star.Click()
	if s.current.starred || len(c.pending) != 1 || len(edits) != 0 {
		t.Fatal("reversing a star must cancel just that upload")
	}
	expireUploads(s)
	wait(func() bool { return c.failure != nil })
	checkRefreshTip("Retry uploading changes (Ctrl+R)")
	if s.refresh.Text() != "Retry" || !s.current.read || len(c.pending) != 1 {
		t.Fatal("failed write should retain local edit and offer retry")
	}
	s.refresh.Click()
	wait(func() bool { return len(c.pending) == 0 })
	checkRefreshTip("Reconnect or retry (Ctrl+R)")
	s.star.Click()
	expireUploads(s)
	wait(func() bool { return c.failure != nil })
	s.star.Click()
	checkRefreshTip("Sign in again (Ctrl+R)")
	if s.refresh.Text() != "Sign in again" || s.current.starred {
		t.Fatal("session expiry lost the latest toggle")
	}
	s.refresh.Click()
	if !d.address.IsReadOnly() || !d.user.IsReadOnly() {
		t.Fatal("reauthentication must stay on the same account")
	}
	d.saved.Click()
	wait(func() bool { return c.failure == nil })
	if len(c.pending) != 1 || !s.uploadTimer.IsActive() || s.current.starred {
		t.Fatal("reauthentication must retain the delayed corrective edit")
	}
	expireUploads(s)
	wait(func() bool { return len(c.pending) == 0 })
	close(edits)
	var got []string
	for e := range edits {
		got = append(got, e)
	}
	read, star := "user/-/state/com.google/read", "user/-/state/com.google/starred"
	want := []string{"1:" + read + ":", "1:" + read + ":", "1:" + star + ":", "1::" + star}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected edit order: %v", got)
	}
	if !s.current.read || s.current.name != "Orbit" || s.refresh.IsEnabled() {
		t.Fatal("reauthentication lost the current article or left Retry enabled")
	}

	// Restart from the paged cache, change both flags without a connection,
	// and reconnect to a first page which still reports the old values.
	original := s.transport
	restart := func() {
		t.Helper()
		if !s.Close() {
			t.Fatal("could not save library")
		}
		lib, err := db.Restore(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		s = newShell(nil, func(*qt.QUrl) bool { return false })
		s.db = db
		s.showLibrary(lib)
		d = s.signIn
	}
	restart()
	defer s.Delete()
	if len(s.items) != 2 || s.current.name != "Orbit" || !s.current.read || s.session.client != nil {
		t.Fatal("offline startup lost a page or the open article")
	}
	if s.session.lastSync != c.lastSync || !strings.Contains(s.refresh.AccessibleDescription(), s.lastSuccessfulSync()) {
		t.Fatal("offline startup should restore the saved sync timestamp")
	}
	s.read.Click()
	s.read.Click()
	if len(s.session.pending) != 0 {
		t.Fatal("reversed offline edit should not be uploaded")
	}
	s.read.Click()
	s.star.Click()
	deadline := s.session.pending[0].UploadAt
	s.search.SetText("first")
	s.unreadOnly.Click()
	restart()
	if !s.unreadOnly.IsChecked() {
		t.Fatal("restart lost unread only")
	}
	defer s.Delete()
	if len(s.session.pending) != 2 || !s.current.starred || s.current.read || s.session.pending[0].UploadAt != deadline {
		t.Fatal("expected latest pending value per flag")
	}
	uploaded := make(chan string, 4)
	s.transport = testTransport(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/edit-tag") {
			uploaded <- r.FormValue("i") + ":" + r.FormValue("a") + ":" + r.FormValue("r")
			writeResponse(t, w, "OK")
			return
		}
		original.(testTransport)(w, r)
	})
	s.refresh.Click()
	qt.QCoreApplication_ProcessEvents()
	if !d.submit.IsDefault() || !d.password.HasFocus() {
		t.Fatalf("reconnect dialog default sign-in=%t password focus=%t", d.submit.IsDefault(), d.password.HasFocus())
	}
	d.saved.Click()
	wait(func() bool { return s.session.client != nil && !s.session.busy && s.session.syncing == nil })
	if !s.unreadOnly.IsChecked() {
		t.Fatal("reconnect lost unread only")
	}
	if !s.uploadTimer.IsActive() || len(uploaded) != 0 || s.session.pending[0].UploadAt != deadline {
		t.Fatal("reconnect changed the upload deadline")
	}
	expireUploads(s)
	wait(func() bool { return len(s.session.pending) == 0 })
	lib, err := db.Restore(t.Context())
	if err != nil || len(lib.Pending) != 0 || len(uploaded) != 2 || <-uploaded != "1::"+read || <-uploaded != "1:"+star+":" {
		t.Fatal("reconnect did not upload and acknowledge the latest offline edits")
	}
	if len(older) != 0 || !s.current.starred || s.current.read || s.current.name != "Orbit" || s.search.Text() != "first" || len(s.items) != 2 {
		t.Fatal("reconnect overwrote the local edits or view")
	}
	s.search.Clear()
	s.openPreview()
	s.account.Click()
	if s.session != nil || s.current != nil || len(s.items) != 0 || s.IsVisible() || !s.signIn.demo.IsVisible() {
		t.Fatal("disconnect did not return to the connection screen")
	}
	d.forget.Click()
	wait(d.submit.IsEnabled)
	d.saved.Click()
	wait(d.submit.IsEnabled)
	if s.session != nil || d.message.Text() != "No saved sign-in available. Enter your details to sign in for this session." {
		t.Fatal("forgotten sign-in is still accessible")
	}
	keyring.MockInitWithError(errors.New("locked"))
	d.address.SetText("https://example.invalid/rss")
	d.user.SetText("reader")
	d.password.SetText("fixture")
	d.remember.SetChecked(true)
	d.submit.Click()
	wait(func() bool { return s.session != nil && s.session.syncing == nil })
	orbit := slices.IndexFunc(s.items, func(a article) bool { return a.id == "1" })
	if len(s.items) != 2 || orbit < 0 || s.items[orbit].read || !s.items[orbit].starred || len(s.session.pending) != 0 {
		t.Fatal("disconnect or incomplete flags changed the saved library")
	}
	if !strings.Contains(s.status.Text(), "session only") {
		t.Fatal("expected an explicit session-only fallback")
	}
	s.account.Click()

	// Cancelling the modal must also cancel the HTTP request.
	started, stopped := make(chan struct{}), make(chan struct{})
	s.transport = testTransport(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(stopped)
	})
	if !d.IsVisible() {
		t.Fatal("missing connection dialog after disconnect")
	}
	d.address.SetText("https://example.invalid/rss")
	d.user.SetText("reader")
	d.password.SetText("fixture")
	d.submit.Click()
	wait(func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	})
	d.Reject()
	wait(func() bool {
		select {
		case <-stopped:
			return true
		default:
			return false
		}
	})
	if d.password.Text() != "" || s.session != nil {
		t.Fatal("cancelled login retained account data")
	}
	s.Close()
}

func waitForGUI(t *testing.T, done func() bool) {
	t.Helper()
	until := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(until) {
			t.Fatal("timed out waiting for GUI update")
		}
		qt.QCoreApplication_ProcessEvents()
		time.Sleep(time.Millisecond)
	}
}

func closeTestLibrary(t *testing.T, db *store.DB) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Error(err)
	}
}

func writeResponse(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Error(err)
	}
}

// Exercise the real single-shot timer without waiting a minute per edit.
// Move only the in-memory deadlines, keeping the persisted values intact.
func expireUploads(s *shell) {
	for i := range s.session.pending {
		s.session.pending[i].UploadAt = time.Now().UnixMilli() + 10
	}
	s.runNext()
}

func checkAutomaticReconnect(t *testing.T) {
	keyring.MockInit()
	defer keyring.MockRestore()
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	lib := store.Library{ID: 1, User: "reader", Endpoint: "https://example.invalid/api/greader.php", Articles: []store.Article{{ID: "old", Title: "Cached"}}}
	s.transport = testTransport(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	s.showLibrary(lib)
	if s.stopConnect != nil || s.autoConnect.IsChecked() {
		t.Fatal("automatic login without consent")
	}
	s.autoConnect.Trigger()
	waitForGUI(t, func() bool { return s.stopConnect == nil })
	if s.retryConnect.IsActive() || s.signIn.IsVisible() || s.current.name != "Cached" {
		t.Fatal("missing saved credentials interrupted offline reading")
	}
	if err := keyring.Set(keyringService, keyringAccount, `{"Endpoint":"https://example.invalid","Username":"reader","Password":"fixture"}`); err != nil {
		t.Fatal(err)
	}
	s.reconnectSaved()
	waitForGUI(t, s.retryConnect.IsActive)
	if !s.currentView().AutoConnect || s.retryConnect.Interval() != 60000 || s.session.client != nil {
		t.Fatal("missing quiet retry")
	}
	if got := s.accountSummary.Text(); !strings.Contains(got, "Next reconnect at") || !strings.Contains(got, "Cached articles are available") {
		t.Fatalf("missing offline retry details: %q", got)
	}
	s.transport = testTransport(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) })
	s.reconnectSaved()
	waitForGUI(t, func() bool { return s.stopConnect == nil })
	if s.retryConnect.IsActive() || s.signIn.IsVisible() {
		t.Fatal("automatic login retried rejected credentials")
	}
	s.autoConnect.Trigger()
	if s.currentView().AutoConnect {
		t.Fatal("could not disable automatic login")
	}
	s.Close()
}

func checkActiveReconnect(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	defer keyring.MockRestore()
	const endpoint = "https://example.invalid/api/greader.php"
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), endpoint, "reader", nil, []store.Article{{ID: "cached", Title: "Cached"}})
	if err != nil {
		t.Fatal(err)
	}
	lib.View.AutoConnect = true
	if err := keyring.Set(keyringService, keyringAccount, `{"Endpoint":"https://example.invalid","Username":"reader","Password":"fixture"}`); err != nil {
		t.Fatal(err)
	}
	var signIns, pulls atomic.Int32
	var reject atomic.Bool
	transport := testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			signIns.Add(1)
			if r.FormValue("Email") != "reader" || r.FormValue("Passwd") != "fixture" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/subscription/list":
			if pulls.Add(1) == 1 || reject.Load() {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeResponse(t, w, `{"subscriptions":[]}`)
		case "reader/api/0/tag/list":
			writeResponse(t, w, `{"tags":[]}`)
		case "reader/api/0/stream/contents/reading-list":
			writeResponse(t, w, `{"items":[{"id":"cached","title":"Cached","categories":[]}]}`)
		case "reader/api/0/stream/items/ids":
			writeResponse(t, w, `{"itemRefs":[]}`)
		default:
			t.Errorf("unexpected request during recovery: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	client, err := freshrss.Login(t.Context(), transport, endpoint, "reader", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db, s.transport = db, transport
	c := &session{client: client, initial: lib}
	s.connected(c)
	s.star.Click()
	if len(c.pending) != 1 {
		t.Fatal("expected a queued local edit")
	}
	wantEdit := c.pending[0]
	s.syncNow()
	waitForGUI(t, func() bool { return c.syncing == nil && s.stopConnect == nil })
	if c.syncFailure != nil || c.client == client || signIns.Load() != 2 || pulls.Load() != 2 || s.signIn.IsVisible() {
		t.Fatal("sync did not recover with the saved sign-in")
	}
	if s.session != c || s.current == nil || s.current.id != "cached" || !s.current.starred || len(c.pending) != 1 || c.pending[0] != wantEdit {
		t.Fatal("automatic reauthentication changed the cached selection or queued edit")
	}

	reject.Store(true)
	s.syncNow()
	waitForGUI(t, func() bool { return c.syncing == nil && s.stopConnect == nil })
	if !errors.Is(c.syncFailure, freshrss.ErrAuth) || signIns.Load() != 3 || pulls.Load() != 4 ||
		s.retryConnect.IsActive() || s.signIn.IsVisible() || !s.refresh.IsEnabled() || s.refresh.Text() != "Sign in again" {
		t.Fatal("repeated authorization failure should offer manual sign-in after one recovery attempt")
	}
	s.Close()
}
