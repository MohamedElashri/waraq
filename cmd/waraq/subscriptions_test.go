package main

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/publicweb"
	"waraq/internal/store"
)

func checkLibrarySubscriptionPlacement(t *testing.T) {
	t.Helper()
	s := newShell(sampleLibrary(), func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.Resize(1200, 780)
	s.Show()
	events := qt.QCoreApplication_ProcessEvents
	events()

	checkTrailing := func() {
		t.Helper()
		edge := s.libraryHeader.X() + s.subscribe.X() + s.subscribe.Width()
		if gap := s.libraryPane.Width() - edge; !s.subscribe.IsVisible() || gap < 0 || gap > s.FontMetrics().Height() {
			t.Fatalf("Add Feeds should be visible at the Library edge in %s, gap %d", s.workspace.Layout, gap)
		}
	}
	for _, layout := range []string{columns, stacked, mirrored} {
		s.arrangePanes(layout)
		for _, width := range []int{100, 60, minToolbarWidthPercent} {
			s.workspace.ToolbarWidthPercent = width
			s.fitToolbar()
			events()
			checkTrailing()
		}
	}

	s.list.SetFocus()
	s.Resize(540, 780)
	events()
	if s.compactPage != compactTimeline || s.subscribe.IsVisible() {
		t.Fatal("Add Feeds should stay with the Library when the compact timeline is open")
	}
	s.showCompactPage(compactLibrary)
	events()
	checkTrailing()
	s.showCompactPage(compactReader)
	events()
	if s.compactPage != compactReader || s.subscribe.IsVisible() {
		t.Fatal("Add Feeds should stay with the Library when the compact reader is open")
	}

	s.Resize(1200, 780)
	events()
	v := s.currentView()
	v.Workspace.ToolbarOrder = append([]string{"subscribe"}, v.Workspace.ToolbarOrder...)
	v.Workspace.HiddenTools = append([]string{"subscribe"}, v.Workspace.HiddenTools...)
	s.restoreWorkspace(v)
	events()
	if s.subscribe.IsVisible() || slices.Contains(s.workspace.ToolbarOrder, "subscribe") ||
		!slices.Equal(s.workspace.HiddenToolbarControls, []string{"library", "share", "subscribe"}) {
		t.Fatal("moving Add Feeds should preserve its old hidden setting and unaffected custom controls")
	}
	v.Workspace.ToolbarOrder = []string{"star", "subscribe", "read"}
	v.Workspace.HiddenToolbarControls = []string{"images"}
	s.restoreWorkspace(v)
	events()
	if s.subscribe.IsVisible() || !slices.Equal(s.workspace.HiddenToolbarControls, []string{"images", "subscribe"}) {
		t.Fatal("moving Add Feeds should preserve explicitly chosen controls")
	}
	s.workspace.HiddenToolbarControls = []string{"library", "share"}
	s.applyToolbar(s.toolbarChoices(s.workspace), false)
	events()
	checkTrailing()
}

func checkSubscriptionActions(t *testing.T) {
	t.Helper()
	checkLibrarySubscriptionPlacement(t)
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
	if err := db.Activate(lib.ID); err != nil {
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
		case "reader/api/0/tag/list":
			writeResponse(t, w, `{"tags":[]}`)
		case "reader/api/0/subscription/edit":
			action, feed := r.FormValue("ac"), r.FormValue("s")
			mutations <- action + " " + feed
			if action == "subscribe" && feed == newID {
				if r.FormValue("a") != "user/-/label/News" {
					t.Error("subscription did not send the selected folder to FreshRSS")
				}
				added.Store(true)
			}
			if action == "unsubscribe" && feed == oldID {
				removed.Store(true)
			}
			writeResponse(t, w, "OK")
		case "reader/api/0/subscription/list":
			if removed.Load() {
				writeResponse(t, w, `{"subscriptions":[{"id":"`+newID+`","title":"New feed","categories":[{"label":"News"}]}]}`)
			} else if added.Load() {
				writeResponse(t, w, `{"subscriptions":[{"id":"`+oldID+`","title":"Old feed","categories":[{"label":"News"}]},{"id":"`+newID+`","title":"New feed","categories":[{"label":"News"}]}]}`)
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
	if !s.libraryPane.IsAncestorOf(s.subscribe.QWidget) || s.tools.bar.IsAncestorOf(s.subscribe.QWidget) ||
		!s.subscribe.IsVisible() || !s.subscribe.IsEnabled() ||
		s.subscribe.Icon().IsNull() || s.subscribe.ToolButtonStyle() != qt.ToolButtonIconOnly {
		t.Fatal("Subscribe should appear as an enabled plus button in the Library header")
	}
	addMenu := s.subscribe.Menu()
	if addMenu == nil || s.subscribe.PopupMode() != qt.QToolButton__InstantPopup {
		t.Fatal("the Library plus button should open the feed menu")
	}
	actions := addMenu.Actions()
	if len(actions) != 2 || actions[0].UnsafePointer() != s.subscribe.DefaultAction().UnsafePointer() || actions[1].Text() != "Manage Feeds..." {
		t.Fatal("the Library menu should share the Subscribe and Manage Feeds actions")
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
	if menu := contextMenu("all"); menu != nil {
		menu.Hide()
		t.Fatal("unexpected feed actions for All Articles")
	}
	submitFeed := func(action *qt.QAction, rawURL, expectedFolder string) {
		t.Helper()
		action.Trigger()
		process()
		dialog := qt.QApplication_ActiveModalWidget()
		if dialog == nil || dialog.WindowTitle() != "Subscribe to Feed" || dialog.FocusWidget() == nil || dialog.FocusWidget().AccessibleName() != "Website or feed URL" {
			t.Fatal("Subscribe should open a dedicated dialog with the feed URL focused")
		}
		qt.UnsafeNewQLineEdit(dialog.FocusWidget().UnsafePointer()).SetText(rawURL)
		var folder *qt.QComboBox
		var confirm *qt.QPushButton
		for _, child := range dialog.Children() {
			switch {
			case child.Inherits("QComboBox"):
				combo := qt.UnsafeNewQComboBox(child.UnsafePointer())
				if combo.AccessibleName() == "Folder" {
					folder = combo
				}
			case child.Inherits("QDialogButtonBox"):
				confirm = qt.UnsafeNewQDialogButtonBox(child.UnsafePointer()).Button(qt.QDialogButtonBox__Save)
			}
		}
		if folder == nil || !folder.IsEditable() || folder.CurrentText() != expectedFolder || confirm == nil {
			t.Fatal("Subscribe should prefill the requested folder and allow it to be changed")
		}
		confirm.Click()
	}
	menu := contextMenu("folder:News")
	if menu == nil || len(menu.Actions()) != 1 || menu.Actions()[0].Text() != "Add Feed to This Folder..." {
		t.Fatal("the folder context menu must offer Add Feed to This Folder")
	}
	addToFolder := menu.Actions()[0]
	menu.Hide()
	submitFeed(addToFolder, newURL, "News")
	waitForGUI(t, func() bool {
		sub, subscribed := s.subscriptionForKey("feed:" + newID)
		return subscribed && sub.Folder == "News" && s.session.syncing == nil
	})
	if len(mutations) != 1 || <-mutations != "subscribe "+newID {
		t.Fatal("Subscribe should send one request for the entered feed")
	}
	submitFeed(actions[0], newURL, "")
	if dialog := qt.QApplication_ActiveModalWidget(); dialog != nil && dialog.WindowTitle() == "Subscribe to Feed" && len(mutations) == 0 {
		dialog.Close()
		process()
	} else {
		t.Fatal("subscribing to an existing feed should keep the dialog open without a request")
	}
	checkFeedPreview(t, s, newURL)
	if len(mutations) != 0 {
		t.Fatal("previewing a website or confirming an existing feed sent a subscription mutation")
	}

	for _, mute := range []bool{true, false} {
		menu := contextMenu("feed:" + oldID)
		if menu == nil || len(menu.Actions()) < 4 {
			t.Fatal("missing feed context menu")
		}
		action := menu.Actions()[3]
		if action.Text() != "Mute Notifications" || !action.IsCheckable() || action.IsChecked() == mute {
			t.Fatal("feed menu should show the current notification preference")
		}
		menu.Hide()
		action.Trigger()
		process()
		stored, err := db.Restore(t.Context())
		if err != nil || stored.View.MutedFeeds[oldID] != mute || stored.View.MutedFeeds[newID] || len(mutations) != 0 {
			t.Fatal("muting should persist per feed without editing FreshRSS subscriptions")
		}
	}
	openConfirmation := func() *qt.QMessageBox {
		t.Helper()
		menu := contextMenu("feed:" + oldID)
		if menu == nil {
			t.Fatal("the feed menu did not open")
		}
		actions := menu.Actions()
		if len(actions) != 6 || actions[0].Text() != "Manage Feed..." || actions[1].Text() != "Move to Folder" ||
			actions[2].Text() != "Download Full Text Automatically" || !actions[2].IsCheckable() ||
			actions[3].Text() != "Mute Notifications" || !actions[4].IsSeparator() || actions[5].Text() != "Unsubscribe..." {
			t.Fatal("unexpected order of the feed context menu")
		}
		for _, action := range actions {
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

func checkFeedPreview(t *testing.T, s *shell, subscribedURL string) {
	t.Helper()
	requests := make(chan string, 3)
	canceled := make(chan string, 2)
	discover := func(ctx context.Context, address string) ([]publicweb.Feed, error) {
		requests <- address
		if strings.HasPrefix(address, "https://example.org/slow") {
			<-ctx.Done()
			canceled <- address
			return nil, ctx.Err()
		}
		return []publicweb.Feed{{Title: "Announcements", URL: "https://example.org/news.xml"}, {Title: "Already subscribed", URL: subscribedURL}}, nil
	}
	waitForAddress := func(events <-chan string, want string) {
		t.Helper()
		var got string
		waitForGUI(t, func() bool {
			select {
			case got = <-events:
				return true
			default:
				return false
			}
		})
		if got != want {
			t.Fatalf("preview event for %q, want %q", got, want)
		}
	}
	dialog := s.feedDialog("", "", "", discover)
	process := qt.QCoreApplication_ProcessEvents
	process()
	address := qt.UnsafeNewQLineEdit(dialog.FocusWidget().UnsafePointer())
	var preview, subscribe *qt.QPushButton
	var choices *qt.QComboBox
	var selected *qt.QLineEdit
	for _, child := range dialog.Children() {
		switch {
		case child.Inherits("QPushButton"):
			button := qt.UnsafeNewQPushButton(child.UnsafePointer())
			if button.Text() == "Pre&view" {
				preview = button
			}
		case child.Inherits("QDialogButtonBox"):
			subscribe = qt.UnsafeNewQDialogButtonBox(child.UnsafePointer()).Button(qt.QDialogButtonBox__Save)
		case child.Inherits("QComboBox"):
			box := qt.UnsafeNewQComboBox(child.UnsafePointer())
			if box.AccessibleName() == "Discovered feeds" {
				choices = box
			}
		case child.Inherits("QLineEdit"):
			input := qt.UnsafeNewQLineEdit(child.UnsafePointer())
			if input.AccessibleName() == "Selected feed URL" {
				selected = input
			}
		}
	}
	if preview == nil || subscribe == nil || choices == nil || selected == nil {
		t.Fatal("preview controls missing")
	}
	address.SetText("example.org/slow-edit")
	if len(requests) != 0 {
		t.Fatal("editing an address should not contact its host")
	}
	preview.Click()
	waitForAddress(requests, "https://example.org/slow-edit")
	if subscribe.IsEnabled() {
		t.Fatal("subscribe should be disabled while preview is running")
	}
	address.SetText("example.org")
	waitForAddress(canceled, "https://example.org/slow-edit")
	preview.Click()
	waitForGUI(t, choices.IsVisible)
	waitForAddress(requests, "https://example.org")
	if choices.Count() != 2 || choices.ItemText(1) != "Already subscribed" ||
		choices.CurrentIndex() != -1 || subscribe.IsEnabled() {
		t.Fatal("preview should show titled choices and wait for a selection")
	}
	choices.SetCurrentIndex(1)
	if !selected.IsVisible() || selected.Text() != subscribedURL || !subscribe.IsEnabled() {
		t.Fatal("preview should show the selected feed's address and enable subscribe")
	}
	subscribe.Click()
	duplicate := false
	for _, child := range dialog.Children() {
		if child.Inherits("QLabel") && qt.UnsafeNewQLabel(child.UnsafePointer()).Text() == "You already subscribe to this feed." {
			duplicate = true
			break
		}
	}
	if !duplicate {
		t.Fatal("subscribe should use the selected feed URL rather than the website URL")
	}
	address.SetText("example.org/slow-close")
	preview.Click()
	waitForAddress(requests, "https://example.org/slow-close")
	dialog.Reject()
	waitForAddress(canceled, "https://example.org/slow-close")
}
