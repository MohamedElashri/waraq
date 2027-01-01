package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	qt "github.com/mappu/miqt/qt6"
	"github.com/zalando/go-keyring"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func TestLogindWakeSignal(t *testing.T) {
	signal := func(path dbus.ObjectPath, name string, body ...any) *dbus.Signal {
		return &dbus.Signal{Path: path, Name: name, Body: body}
	}
	const event = logindManager + ".PrepareForSleep"
	if !isWakeSignal(signal(logindPath, event, false)) {
		t.Fatal("ignored logind wake")
	}
	for _, invalid := range []*dbus.Signal{
		nil, signal(logindPath, event, true), signal(logindPath, event),
		signal(logindPath, event, "false"), signal(logindPath, event, false, false),
		signal("/org/freedesktop/other", event, false),
		signal(logindPath, logindManager+".PrepareForShutdown", false),
	} {
		if isWakeSignal(invalid) {
			t.Fatalf("treated %+v as a wake", invalid)
		}
	}
}

func checkWakeRefresh(t *testing.T) {
	t.Helper()
	const endpoint = "https://example.invalid/api/greader.php"
	const interval = 5 * time.Minute
	base := time.Unix(1700000000, 0)
	woke := base.Add(6 * time.Hour)
	keyring.MockInit()
	defer keyring.MockRestore()
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), endpoint, "reader", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	lib.View.LastSync = base.Unix()
	lib.View.SyncMinutes = 5
	lib.View.FullHistoryHead = "known"

	var logins, pulls atomic.Int32
	transport := testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			logins.Add(1)
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/subscription/list":
			pulls.Add(1)
			writeResponse(t, w, `{"subscriptions":[]}`)
		case "reader/api/0/stream/contents/reading-list":
			writeResponse(t, w, `{"items":[]}`)
		case "reader/api/0/stream/items/ids":
			writeResponse(t, w, `{"itemRefs":[]}`)
		case "reader/api/0/tag/list":
			writeResponse(t, w, `{"tags":[]}`)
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
	s.db, s.transport = db, transport
	s.connected(&session{client: client, initial: lib})
	c := s.session
	s.wake.schedule(base)
	oldTimerID := s.syncTimer.TimerId()
	s.refreshAfterWake(base.Add(interval - time.Second))
	if c.syncing != nil || s.syncTimer.TimerId() != oldTimerID {
		t.Fatal("short sleep changed the ordinary refresh schedule")
	}

	s.refreshAfterWake(woke)
	if c.syncing == nil || !s.wake.next.Equal(woke.Add(interval)) ||
		s.syncTimer.Interval() != int(interval.Milliseconds()) || !s.wake.timerNotBefore.After(time.Now()) {
		t.Fatal("wake did not consume the missed tick and schedule one refresh")
	}
	waitForGUI(t, func() bool { return c.syncing == nil })
	stale := qt.NewQTimerEvent(oldTimerID)
	qt.QCoreApplication_SendEvent(s.syncTimer.QObject, stale.QEvent)
	stale.Delete()
	s.periodicRefreshAt(s.wake.timerNotBefore.Add(-time.Millisecond))
	s.refreshAfterWake(woke)
	if c.syncing != nil || pulls.Load() != 1 {
		t.Fatal("a stale timer or repeated wake caused a duplicate refresh")
	}

	s.periodicRefreshAt(s.wake.timerNotBefore)
	if !s.wake.next.After(time.Now()) || c.syncing == nil {
		t.Fatal("ordinary periodic refresh did not advance the wake deadline")
	}
	current := c.syncing
	s.wake.schedule(base)
	s.refreshAfterWake(woke)
	if c.syncing != current {
		t.Fatal("wake replaced a refresh in flight")
	}
	waitForGUI(t, func() bool { return c.syncing == nil })
	if pulls.Load() != 2 {
		t.Fatal("wake launched another request during periodic refresh")
	}

	s.applySyncPreferences(manualSync, 0)
	s.refreshAfterWake(woke)
	if c.syncing != nil || !s.wake.next.IsZero() {
		t.Fatal("manual refresh preference did not disable wake refresh")
	}
	s.applySyncPreferences(10, 0)
	s.refreshAfterWake(s.wake.next.Add(-time.Second))
	if c.syncing != nil || s.syncTimer.Interval() != 600000 {
		t.Fatal("changing the interval retained an outdated wake deadline")
	}

	c.client = nil
	s.updateSyncTimer()
	s.wake.schedule(base)
	s.refreshAfterWake(woke)
	if s.stopConnect != nil || logins.Load() != 1 {
		t.Fatal("wake reconnected without the saved sign-in preference")
	}
	data, err := json.Marshal(credentials{Endpoint: endpoint, Username: "reader", Password: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if err = keyring.Set(keyringService, keyringAccount, string(data)); err != nil {
		t.Fatal(err)
	}
	s.autoConnect.SetChecked(true)
	s.wake.schedule(base)
	s.refreshAfterWake(woke)
	if s.stopConnect == nil {
		t.Fatal("wake did not use the saved reconnect")
	}
	s.wake.schedule(base)
	s.refreshAfterWake(woke)
	waitForGUI(t, func() bool { return c.client != nil && c.syncing == nil })
	if logins.Load() != 2 || pulls.Load() != 3 {
		t.Fatal("wake duplicated reconnect work or failed to catch up")
	}

	c.syncFailure = freshrss.ErrAuth
	c.lastSync = base.Unix()
	s.wake.schedule(base)
	s.refreshAfterWake(woke)
	waitForGUI(t, func() bool { return c.canLoadRemote() && c.syncing == nil })
	if s.session != c || logins.Load() != 3 || pulls.Load() != 4 {
		t.Fatal("wake did not restore the expired session and refresh once")
	}
}
