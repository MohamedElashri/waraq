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

func checkSubscriptionActions(t *testing.T) {
	t.Helper()
	const endpoint = "https://example.invalid/api/greader.php"
	const oldURL, newURL = "https://feeds.example.invalid/old.xml", "https://feeds.example.invalid/new.xml"
	const oldID, newID = "feed/" + oldURL, "feed/" + newURL
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), endpoint, "reader",
		[]freshrss.Subscription{{ID: oldID, Title: "Old feed", Folder: "News"}},
		[]store.Article{{ID: "entry", FeedID: oldID, Title: "Cached article"}})
	if err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	s.showLibrary(lib)
	if s.subscribe.IsEnabled() {
		t.Fatal("offline subscriptions should be unavailable")
	}

	mutations := make(chan string, 4)
	var added, removed atomic.Bool
	transport := testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/subscription/edit":
			action, feed := r.FormValue("ac"), r.FormValue("s")
			mutations <- action + " " + feed
			if action == "subscribe" && feed == newID {
				added.Store(true)
			}
			if action == "unsubscribe" && feed == oldID {
				removed.Store(true)
			}
			writeResponse(t, w, "OK")
		case "reader/api/0/subscription/list":
			if removed.Load() {
				writeResponse(t, w, `{"subscriptions":[{"id":"`+newID+`","title":"New feed"}]}`)
			} else if added.Load() {
				writeResponse(t, w, `{"subscriptions":[{"id":"`+oldID+`","title":"Old feed","categories":[{"label":"News"}]},{"id":"`+newID+`","title":"New feed"}]}`)
			} else {
				writeResponse(t, w, `{"subscriptions":[{"id":"`+oldID+`","title":"Old feed","categories":[{"label":"News"}]}]}`)
			}
		case "reader/api/0/stream/contents/reading-list":
			writeResponse(t, w, `{"items":[{"id":"entry","title":"Cached article","origin":{"streamId":"`+oldID+`"},"categories":[]}]}`)
		case "reader/api/0/stream/items/ids":
			writeResponse(t, w, `{"itemRefs":[]}`)
		default:
			t.Errorf("unexpected subscription test request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	client, err := freshrss.Login(t.Context(), transport, endpoint, "reader", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	s.connected(&session{client: client, initial: lib})
	process := qt.QCoreApplication_ProcessEvents
	process()
	if !s.tools.bar.IsAncestorOf(s.subscribe.QWidget) || !s.subscribe.IsVisible() || !s.subscribe.IsEnabled() ||
		s.subscribe.Icon().IsNull() || s.subscribe.ToolButtonStyle() != qt.ToolButtonIconOnly {
		t.Fatal("Subscribe should appear as an enabled plus button in the top toolbar")
	}
	addMenu := s.subscribe.Menu()
	if addMenu == nil || s.subscribe.PopupMode() != qt.QToolButton__InstantPopup {
		t.Fatal("the toolbar plus button should open the feed menu")
	}
	actions := addMenu.Actions()
	if len(actions) != 2 || actions[0].UnsafePointer() != s.subscribe.DefaultAction().UnsafePointer() || actions[1].Text() != "Manage Feeds..." {
		t.Fatal("the toolbar menu should share the Subscribe and Manage Feeds actions")
	}
	submitFeed := func(rawURL string) {
		t.Helper()
		actions[0].Trigger()
		process()
		dialog := qt.QApplication_ActiveModalWidget()
		if dialog == nil || dialog.WindowTitle() != "Subscribe to Feed" || dialog.FocusWidget() == nil || dialog.FocusWidget().AccessibleName() != "Feed URL" {
			t.Fatal("Subscribe should open a dedicated dialog with the feed URL focused")
		}
		qt.UnsafeNewQLineEdit(dialog.FocusWidget().UnsafePointer()).SetText(rawURL)
		for _, child := range dialog.Children() {
			if child.Inherits("QDialogButtonBox") {
				qt.UnsafeNewQDialogButtonBox(child.UnsafePointer()).Button(qt.QDialogButtonBox__Save).Click()
				return
			}
		}
		t.Fatal("missing Subscribe button")
	}
	submitFeed(newURL)
	waitForGUI(t, func() bool {
		_, subscribed := s.subscriptionForKey("feed:" + newID)
		return subscribed && s.session.syncing == nil
	})
	if len(mutations) != 1 || <-mutations != "subscribe "+newID {
		t.Fatal("Subscribe should send one request for the entered feed")
	}
	submitFeed(newURL)
	if dialog := qt.QApplication_ActiveModalWidget(); dialog != nil && dialog.WindowTitle() == "Subscribe to Feed" && len(mutations) == 0 {
		dialog.Close()
		process()
	} else {
		t.Fatal("subscribing to an existing feed should keep the dialog open without a request")
	}

	contextMenu := func(key string) *qt.QMenu {
		t.Helper()
		s.selectScope(key)
		s.tree.SetFocus()
		point := qt.NewQPoint()
		defer point.Delete()
		event := qt.NewQContextMenuEvent2(qt.QContextMenuEvent__Keyboard, point)
		defer event.Delete()
		qt.QCoreApplication_SendEvent(s.tree.QObject, event.QEvent)
		process()
		popup := qt.QApplication_ActivePopupWidget()
		if popup == nil {
			return nil
		}
		if !popup.Inherits("QMenu") {
			t.Fatal("expected the Library context menu")
		}
		return qt.UnsafeNewQMenu(popup.UnsafePointer())
	}
	for _, key := range []string{"all", "folder:News"} {
		if menu := contextMenu(key); menu != nil {
			menu.Hide()
			t.Fatalf("unexpected feed actions for %s", key)
		}
	}
	openConfirmation := func() *qt.QMessageBox {
		t.Helper()
		menu := contextMenu("feed:" + oldID)
		if menu == nil || len(menu.Actions()) != 3 || menu.Actions()[0].Text() != "Manage Feed..." {
			t.Fatal("the feed menu should contain Manage Feed and Unsubscribe")
		}
		for _, action := range menu.Actions() {
			if action.Text() == "Unsubscribe..." {
				menu.Hide()
				action.Trigger()
				process()
				modal := qt.QApplication_ActiveModalWidget()
				if modal != nil && modal.Inherits("QMessageBox") {
					return qt.UnsafeNewQMessageBox(modal.UnsafePointer())
				}
				break
			}
		}
		t.Fatal("the feed context menu did not offer confirmation")
		return nil
	}
	confirm := openConfirmation()
	if confirm.DefaultButton().UnsafePointer() != confirm.Button(qt.QMessageBox__Cancel).UnsafePointer() || confirm.Text() != "Unsubscribe from Old feed?" {
		t.Fatal("Unsubscribe should name the feed and default to Cancel")
	}
	confirm.Button(qt.QMessageBox__Cancel).Click()
	process()
	if len(mutations) != 0 {
		t.Fatal("Cancel sent an unsubscribe request")
	}
	s.star.Click()
	s.unsubscribeFeed("feed:" + oldID)
	process()
	if len(s.session.pending) != 1 || qt.QApplication_ActiveModalWidget() != nil || len(mutations) != 0 {
		t.Fatal("Unsubscribe should wait for queued changes to that feed")
	}
	s.star.Click()
	confirm = openConfirmation()
	for _, button := range confirm.Buttons() {
		if confirm.ButtonRole(button) == qt.QMessageBox__DestructiveRole {
			button.Click()
			break
		}
	}
	waitForGUI(t, func() bool {
		_, subscribed := s.subscriptionForKey("feed:" + oldID)
		return !subscribed && s.session.syncing == nil
	})
	if len(mutations) != 1 || <-mutations != "unsubscribe "+oldID {
		t.Fatal("confirmation should unsubscribe only the selected feed")
	}
	s.Close()
}
