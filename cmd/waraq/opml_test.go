package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/opml"
	"waraq/internal/store"
)

func checkOPMLWorkflow(t *testing.T) {
	t.Helper()
	const endpoint = "https://example.invalid/api/greader.php"
	const existing = `{"id":"feed/2","title":"Local news","url":"https://news.example/","categories":[{"label":"News"}]}`
	const added = `{"id":"feed/3","title":"Physics & astronomy","url":"https://journal.example/rss","categories":[{"label":"Science"}]}`
	const missingURL = `{"id":"feed/42","title":"No address"}`
	type edit struct{ action, id, folder, title string }
	requests := make(chan edit, 4)
	var subscribed, holdImport atomic.Bool
	transport := testTransport(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/greader.php/") {
		case "accounts/ClientLogin":
			writeResponse(t, w, "Auth=fixture")
		case "reader/api/0/token":
			writeResponse(t, w, "fixture")
		case "reader/api/0/tag/list":
			writeResponse(t, w, `{"tags":[]}`)
		case "reader/api/0/subscription/list":
			list := existing + "," + missingURL
			if subscribed.Load() {
				list += "," + added
			}
			writeResponse(t, w, `{"subscriptions":[`+list+`]}`)
		case "reader/api/0/subscription/edit":
			change := edit{r.FormValue("ac"), r.FormValue("s"), r.FormValue("a"), r.FormValue("t")}
			requests <- change
			if change.id == "feed/https://journal.example/rss" {
				subscribed.Store(true)
				writeResponse(t, w, "OK")
			} else {
				if holdImport.Load() {
					<-r.Context().Done()
				}
				w.WriteHeader(http.StatusBadRequest)
			}
		case "reader/api/0/stream/contents/reading-list":
			writeResponse(t, w, `{"items":[]}`)
		case "reader/api/0/stream/items/ids":
			writeResponse(t, w, `{"itemRefs":[]}`)
		default:
			t.Errorf("unexpected OPML workflow request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	client, err := freshrss.Login(t.Context(), transport, endpoint, "reader", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), endpoint, "reader", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.db = db
	s.connected(&session{client: client, initial: lib})
	defer s.Close()
	path := filepath.Join(dir, "import.opml")
	const input = `<opml version="2.0"><body>
	<outline text="News"><outline type="rss" text="Already subscribed" xmlUrl="https://NEWS.example:443/#section" /></outline>
	<outline text="Science">
	  <outline type="rss" text="Physics &amp; astronomy" xmlUrl="https://journal.example/rss" />
	  <outline type="atom" text="Repeated" xmlUrl="https://journal.example/rss#articles" />
	  <outline type="rss" text="Broken address" xmlUrl="file:///test.xml" />
	  <outline type="rss" text="Rejected by server" xmlUrl="https://dead.example/feed" />
	</outline></body></opml>`
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	preview := func(count int, counts string) (*qt.QDialog, *qt.QTreeWidget, *qt.QLabel, *qt.QPushButton) {
		t.Helper()
		dialog := s.previewOPML(s.session, path)
		var list *qt.QTreeWidget
		var status *qt.QLabel
		var confirm *qt.QPushButton
		for _, child := range dialog.Children() {
			switch {
			case child.Inherits("QTreeWidget"):
				list = qt.UnsafeNewQTreeWidget(child.UnsafePointer())
			case child.Inherits("QLabel"):
				status = qt.UnsafeNewQLabel(child.UnsafePointer())
			case child.Inherits("QDialogButtonBox"):
				box := qt.UnsafeNewQDialogButtonBox(child.UnsafePointer())
				for _, button := range box.Buttons() {
					if box.ButtonRole(button) == qt.QDialogButtonBox__AcceptRole {
						confirm = qt.UnsafeNewQPushButton(button.UnsafePointer())
					}
				}
			}
		}
		if list == nil || status == nil || confirm == nil {
			t.Fatal("OPML preview controls missing")
		}
		waitForGUI(t, confirm.IsEnabled)
		if list.TopLevelItemCount() != count || list.TopLevelItem(0).Text(1) != "Science" ||
			!strings.Contains(status.Text(), counts) || !strings.Contains(status.Text(), "without a comparable URL (1)") || len(requests) != 0 {
			t.Fatal("preview should show only additions and their folders before any writes")
		}
		return dialog, list, status, confirm
	}
	dialog, _, _, _ := preview(2, "Duplicates (2) and unusable URLs (1)")
	dialog.Reject()
	dialog, list, status, confirm := preview(2, "Duplicates (2) and unusable URLs (1)")
	confirm.Click()
	waitForGUI(t, func() bool {
		_, visible := s.subscriptionForKey("feed:feed/3")
		return visible && s.session.syncing == nil && strings.HasPrefix(status.Text(), "Added 1.")
	})
	if len(requests) != 2 ||
		<-requests != (edit{"subscribe", "feed/https://journal.example/rss", "user/-/label/Science", "Physics & astronomy"}) ||
		<-requests != (edit{"subscribe", "feed/https://dead.example/feed", "user/-/label/Science", "Rejected by server"}) {
		t.Fatal("confirmation should add only previewed feeds with their titles and folders")
	}
	if list.TopLevelItemCount() != 1 || list.TopLevelItem(0).Text(0) != "Rejected by server" || !strings.Contains(status.Text(), "Could not confirm 1.") {
		t.Fatal("partial failures should name the unconfirmed feed")
	}
	dialog.Reject()
	holdImport.Store(true)
	dialog, _, status, confirm = preview(1, "Duplicates (3) and unusable URLs (1)")
	confirm.Click()
	waitForGUI(t, func() bool { return len(requests) == 1 })
	dialog.Reject()
	waitForGUI(t, func() bool {
		return !s.session.editing && s.session.syncing == nil && strings.HasPrefix(status.Text(), "Added 0.")
	})
	if (<-requests).id != "feed/https://dead.example/feed" || !strings.Contains(status.Text(), "Could not confirm 1.") {
		t.Fatal("stopping an import should cancel the active request and report it as unconfirmed")
	}
	dialog.Reject()

	path = filepath.Join(dir, "subscriptions.opml")
	s.chooseOPML(true)
	qt.QCoreApplication_ProcessEvents()
	modal := qt.QApplication_ActiveModalWidget()
	if modal == nil || !modal.Inherits("QFileDialog") {
		t.Fatal("export should use a native save dialog")
	}
	files := qt.UnsafeNewQFileDialog(modal.UnsafePointer())
	if files.AcceptMode() != qt.QFileDialog__AcceptSave || files.DefaultSuffix() != "opml" {
		t.Fatal("export should offer to save an OPML file")
	}
	files.SetDirectory(dir)
	if selected := files.SelectedFiles(); len(selected) != 1 || selected[0] != path {
		t.Fatalf("file dialog selected %v, want %s", selected, path)
	}
	files.Accept()
	waitForGUI(t, func() bool { return strings.HasPrefix(s.StatusBar().CurrentMessage(), "Exported 2 feeds.") })
	if !strings.Contains(s.StatusBar().CurrentMessage(), "Skipped subscriptions without a portable URL (1)") {
		t.Fatal("export should report omitted subscriptions")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	feeds, skipped, err := opml.Read(file)
	if err != nil || skipped != 0 || len(feeds) != 2 || feeds[0].Folder != "News" || feeds[1].Folder != "Science" {
		t.Fatalf("bad export: %+v, %d skipped, error %v", feeds, skipped, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := saveOPML(ctx, path, nil); err != context.Canceled {
		t.Fatalf("cancelled export should leave the existing file intact, got %v", err)
	}
}
