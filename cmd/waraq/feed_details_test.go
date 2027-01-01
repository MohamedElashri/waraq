package main

import (
	"path/filepath"
	"slices"
	"testing"

	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/freshrss"
	"waraq/internal/store"
)

func checkFeedDetails(t *testing.T) {
	t.Helper()
	const rss = "https://example.org/news.xml"
	const website = "https://example.org/news"
	db, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestLibrary(t, db)
	lib, err := db.Import(t.Context(), "https://example.invalid", "reader", []freshrss.Subscription{
		{ID: "feed/1", Title: "Morning news", Folder: "News", FeedURL: rss, WebsiteURL: website},
		{ID: "feed/2", Title: "Restricted feed", FeedURL: "https://example.org/restricted?api-key="},
	}, nil)
	if err != nil || len(lib.Subscriptions) != 2 || lib.Subscriptions[0].FeedURL != rss || lib.Subscriptions[1].FeedURL != "" {
		t.Fatal("cached feed details must retain portable URLs and exclude credential-bearing URLs")
	}
	var opened string
	s := newShell(nil, func(u *qt.QUrl) bool { opened = u.ToString(); return true })
	defer s.Delete()
	s.db = db
	s.showLibrary(lib)
	d := s.manageFeeds("feed:feed/1", false)
	if d == nil || d.WindowTitle() != "Feed Details" {
		t.Fatal("cached subscriptions should offer read-only feed details offline")
	}
	qt.QCoreApplication_ProcessEvents()
	var feedURL, site *qt.QLineEdit
	var copyURL, openSite *qt.QPushButton
	var feeds *qt.QComboBox
	for _, child := range d.Children() {
		switch {
		case child.Inherits("QLineEdit"):
			input := qt.UnsafeNewQLineEdit(child.UnsafePointer())
			switch input.AccessibleName() {
			case "RSS URL":
				feedURL = input
			case "Publisher website":
				site = input
			}
		case child.Inherits("QPushButton"):
			button := qt.UnsafeNewQPushButton(child.UnsafePointer())
			switch button.AccessibleName() {
			case "Copy Feed URL":
				copyURL = button
			case "Open Website":
				openSite = button
			}
		case child.Inherits("QComboBox"):
			combo := qt.UnsafeNewQComboBox(child.UnsafePointer())
			if combo.ItemText(0) == "News / Morning news" {
				feeds = combo
			}
		}
	}
	if feeds == nil || feedURL == nil || site == nil || copyURL == nil || openSite == nil ||
		!feedURL.IsVisible() || !feedURL.IsReadOnly() || feedURL.Text() != rss || site.Text() != website {
		t.Fatal("feed details did not show the selected subscription's addresses")
	}
	copyURL.Click()
	openSite.Click()
	if got := qt.QGuiApplication_Clipboard().Text(); got != rss || opened != website {
		t.Fatal("feed actions did not copy and open the expected addresses")
	}
	feeds.SetCurrentIndex(1)
	if feedURL.Text() != "" || site.Text() != "" || copyURL.IsEnabled() || openSite.IsEnabled() {
		t.Fatal("switching feeds should clear and disable missing address details")
	}
	d.Close()
	s.Close()
}

func TestSubscriptionArgs(t *testing.T) {
	const url = "https://example.org/feed.xml"
	wantQt := []string{"waraq", "-style", "fusion", "-platform", "offscreen"}
	qtOptions, got, err := subscriptionArgs([]string{"waraq", "-style", "fusion", "--subscribe", url, "-platform", "offscreen"})
	if err != nil || got != url || !slices.Equal(qtOptions, wantQt) {
		t.Fatal("subscription arguments should preserve Qt options and pass through the requested URL")
	}
	if _, got, err = subscriptionArgs([]string{"waraq", "--subscribe=" + url}); got != url || err != nil {
		t.Fatal("an attached subscription URL should work")
	}
	for _, args := range [][]string{
		{"--subscribe"}, {"--subscribe", "file:///tmp/feed.xml"}, {"--subscribe", "https://example.org/feed.xml?token="},
		{"--subscribe", url, "--subscribe=" + url},
	} {
		if _, _, err := subscriptionArgs(append([]string{"waraq"}, args...)); err == nil {
			t.Fatal("expected malformed or conflicting subscription arguments to be rejected")
		}
	}
}

func checkRequestedSubscription(t *testing.T) {
	t.Helper()
	const url = "https://example.org/new.xml"
	s := newShell(nil, func(*qt.QUrl) bool { return false })
	defer s.Delete()
	s.requestedSubscription = url
	s.showLibrary(store.Library{ID: 1})
	if !s.signIn.IsVisible() || s.signIn.message.Text() != "Sign in to review the requested feed." {
		t.Fatal("a pending CLI subscription should ask a cached account to sign in")
	}
	s.signIn.Reject()
	if s.requestedSubscription != "" {
		t.Fatal("canceling sign-in should clear the pending feed")
	}
	s.requestedSubscription = url
	s.session.client = &freshrss.Client{}
	s.showRequestedSubscription()
	qt.QCoreApplication_ProcessEvents()
	d := qt.QApplication_ActiveModalWidget()
	if d == nil || d.WindowTitle() != "Subscribe to Feed" || s.requestedSubscription != "" || s.session.editing {
		t.Fatal("online startup should show the confirmation dialog without mutating subscriptions")
	}
	field := d.FocusWidget()
	if field == nil || !field.Inherits("QLineEdit") || qt.UnsafeNewQLineEdit(field.UnsafePointer()).Text() != url {
		t.Fatal("CLI URL was not prefilled in the subscription dialog")
	}
	d.Close()
	s.Close()
}
