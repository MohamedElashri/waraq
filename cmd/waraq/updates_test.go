package main

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/update"
)

func checkUpdates(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	old := version
	version = "0.1.0"
	defer func() { version = old }()
	var opened string
	s := newShell(sampleLibrary(), func(url *qt.QUrl) bool {
		opened = url.ToString()
		return true
	})
	defer s.Delete()
	s.Show()
	var calls atomic.Int32
	u := &s.updates
	u.transport = testTransport(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeResponse(t, w, `{"tag_name":"v0.2.0"}`)
	})
	s.checkUpdates(false)
	if !u.check.IsEnabled() {
		t.Fatal("demo started an automatic check")
	}
	s.session = &session{cancel: func() {}}
	s.checkUpdates(false)
	if !u.check.IsEnabled() {
		t.Fatal("cached account started an automatic check")
	}
	s.session.client = &freshrss.Client{}
	s.checkUpdates(false)
	s.checkUpdates(false)
	wait := func() { waitForGUI(t, u.check.IsEnabled) }
	wait()
	if calls.Load() != 1 || opened != "" {
		t.Fatal("duplicate check or browser launched without consent")
	}
	dialog := func() *qt.QMessageBox {
		t.Helper()
		w := qt.QApplication_ActiveModalWidget()
		if w == nil || w.WindowTitle() != "Waraq Update" {
			t.Fatal("missing update prompt")
		}
		return qt.UnsafeNewQMessageBox(w.UnsafePointer())
	}
	box := dialog()
	if !strings.Contains(box.Text(), "0.2.0") || box.DefaultButton().Text() != "Cancel" {
		t.Fatal("expected release version and a safe default")
	}
	box.Reject()
	qt.QCoreApplication_ProcessEvents()
	s.checkUpdates(false)
	wait()
	if calls.Load() != 1 || opened != "" {
		t.Fatal("repeated automatic check or cancelled prompt opened release")
	}
	s.session = nil
	u.check.Trigger()
	wait()
	for _, button := range dialog().Buttons() {
		if button.Text() == "View Release" {
			button.Click()
			break
		}
	}
	if calls.Load() != 2 || opened != update.Releases+"/tag/v0.2.0" {
		t.Fatal("manual release check did not open the selected release")
	}
	s.showUpdate(update.Release{Version: version}, true)
	if !strings.Contains(s.StatusBar().CurrentMessage(), "up to date") {
		t.Fatal("no feedback for current version")
	}
	qt.QCoreApplication_ProcessEvents()
	if !s.StatusBar().IsVisible() || s.status.IsVisible() {
		t.Fatal("update result should be visible without the account label")
	}
	s.Close()
}
