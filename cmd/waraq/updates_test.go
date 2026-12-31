package main

import (
	"net/http"
	"slices"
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
	qt.QCoreApplication_ProcessEvents()
	s.showUpdate(update.Release{Version: version}, false)
	if qt.QApplication_ActiveModalWidget() != nil {
		t.Fatal("an automatic check interrupted reading when already current")
	}
	u.transport = testTransport(func(w http.ResponseWriter, _ *http.Request) {
		writeResponse(t, w, `{"tag_name":"v0.1.0"}`)
	})
	u.check.Trigger()
	if u.check.IsEnabled() || s.StatusBar().CurrentMessage() != checkingUpdates {
		t.Fatal("manual check did not show progress")
	}
	wait()
	if !strings.Contains(s.StatusBar().CurrentMessage(), "up to date") {
		t.Fatal("no feedback for current version")
	}
	qt.QCoreApplication_ProcessEvents()
	if !s.StatusBar().IsVisible() || s.status.IsVisible() {
		t.Fatal("update result should be visible without the account label")
	}
	s.StatusBar().ClearMessage()
	box = dialog()
	if !strings.Contains(box.Text(), version+" is up to date") || box.Icon() != qt.QMessageBox__Information {
		t.Fatal("current version result should remain visible after the footer clears")
	}
	box.Close()
	u.transport = testTransport(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	u.check.Trigger()
	wait()
	box = dialog()
	if box.Icon() != qt.QMessageBox__Warning || !strings.Contains(box.Text(), "Could not check") {
		t.Fatal("failed manual check did not show a warning")
	}
	box.Close()
	u.installed = "0.2.0"
	s.promptRestart()
	box = dialog()
	if !strings.Contains(box.Text(), u.installed) || !strings.Contains(box.InformativeText(), "Restart") || box.DefaultButton().Text() != "Cancel" {
		t.Fatal("installed updates must explain how to start the new version")
	}
	box.DefaultButton().Click()
	s.checkUpdates(false)
	if !s.IsVisible() || u.restart || qt.QApplication_ActiveModalWidget() != nil {
		t.Fatal("cancel should keep reading without another automatic prompt")
	}

	opened = ""
	actions := s.menu.Actions()
	check := slices.IndexFunc(actions, func(a *qt.QAction) bool { return a.UnsafePointer() == u.check.UnsafePointer() })
	if check < 0 || check+1 == len(actions) || actions[check+1].Text() != "About Waraq" {
		t.Fatal("About Waraq must appear directly below Check for Updates")
	}
	actions[check+1].Trigger()
	w := qt.QApplication_ActiveModalWidget()
	if w == nil || w.WindowTitle() != "About Waraq" || opened != "" {
		t.Fatal("About must open locally from the application menu")
	}
	box = qt.UnsafeNewQMessageBox(w.UnsafePointer())
	if !strings.Contains(box.Text(), version) || !strings.Contains(box.InformativeText(), "GPL-3.0-or-later") ||
		box.IconPixmap().IsNull() || box.DefaultButton().Text() != "Close" {
		t.Fatal("missing About version, license, icon or default Close action")
	}
	for _, button := range box.Buttons() {
		if button.Text() == "Report a Bug" {
			button.Click()
			break
		}
	}
	if opened != "https://github.com/MohamedElashri/waraq/issues" {
		t.Fatal("About did not open the issue tracker on request")
	}
	restart := func() {
		t.Helper()
		u.check.Trigger()
		for _, button := range dialog().Buttons() {
			if button.Text() == "Restart" {
				button.Click()
				return
			}
		}
		t.Fatal("missing Restart action")
	}
	s.bulk.saving = true
	restart()
	if u.restart || !s.IsVisible() {
		t.Fatal("restart bypassed a pending save")
	}
	s.bulk.saving = false
	restart()
	if !u.restart || s.IsVisible() {
		t.Fatal("confirmed restart should close the reader")
	}
}
