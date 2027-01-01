package main

import (
	"context"
	"fmt"
	"maps"

	"github.com/godbus/dbus/v5"
	qt "github.com/mappu/miqt/qt6"

	"waraq/internal/store"
)

func (s *shell) readingPreferences(v store.View, enabled bool) {
	s.readOnLeave.SetEnabled(enabled)
	s.readOnLeave.SetChecked(!v.ManualRead)
	s.notify.SetEnabled(enabled)
	s.notify.SetChecked(v.Notify)
}

// A new subscription or a flag reconciliation can add historical articles.
// Only count previously unseen, unread items at the head of established feeds.
func notificationArrivalCount(items []article, rows []store.Article, muted map[string]bool, minimum int) int {
	latest := make(map[string]int64)
	known := make(map[string]bool, len(items))
	for _, a := range items {
		known[a.id] = true
		latest[a.feedID] = max(latest[a.feedID], a.published.Unix())
	}
	n := 0
	for _, a := range rows {
		if last, ok := latest[a.FeedID]; ok && !muted[a.FeedID] && !known[a.ID] && !a.Read && a.Published >= last {
			n++
		}
	}
	if n < max(1, minimum) {
		return 0
	}
	return n
}

func (s *shell) notifyArrivals(rows []store.Article) {
	count := notificationArrivalCount(s.items, rows, s.session.mutedFeeds, s.notificationMin)
	if count == 0 {
		return
	}
	background(s.session.ctx, func(ctx context.Context) (struct{}, error) {
		conn, err := dbus.SessionBus()
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, postNotification(ctx, conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications"), count)
	}, func(_ struct{}, err error) {
		if err != nil {
			s.StatusBar().ShowMessage2("Desktop notifications are unavailable.", 4000)
		}
	})
}

func (s *shell) muteFeedNotificationsAction(menu *qt.QMenu, key string) {
	sub, found := s.subscriptionForKey(key)
	if !found {
		return
	}
	c := s.session
	a := menu.AddActionWithText("Mute Notifications")
	a.SetCheckable(true)
	a.SetChecked(c.mutedFeeds[sub.ID])
	a.SetEnabled(s.db != nil && c.account != 0)
	a.OnToggled(func(muted bool) {
		if s.session != c || s.db == nil || c.account == 0 {
			return
		}
		if _, stillSubscribed := s.subscriptionForKey(key); !stillSubscribed {
			return
		}
		before := c.mutedFeeds
		c.mutedFeeds = maps.Clone(before)
		if muted {
			if c.mutedFeeds == nil {
				c.mutedFeeds = make(map[string]bool)
			}
			c.mutedFeeds[sub.ID] = true
		} else {
			delete(c.mutedFeeds, sub.ID)
		}
		view := s.currentView()
		view.Changes = nil
		if err := s.db.SaveView(c.account, view, false); err != nil {
			c.mutedFeeds = before
			s.StatusBar().ShowMessage2("Could not save this feed's notification preference.", 5000)
		}
	})
}

func postNotification(ctx context.Context, service dbus.BusObject, n int) error {
	body := fmt.Sprintf("%d new unread articles", n)
	if n == 1 {
		body = "1 new unread article"
	}
	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant("waraq")}
	return service.CallWithContext(ctx, "org.freedesktop.Notifications.Notify", 0, "Waraq", uint32(0), "waraq", "Waraq", body, []string{}, hints, int32(-1)).Err
}
