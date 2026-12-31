package freshrss

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSubscriptionIcons(t *testing.T) {
	c := Client{endpoint: endpoint, transport: fixture(func(w http.ResponseWriter, _ *http.Request) {
		writeReply(t, w, `{"subscriptions":[
   {"id":"a","iconUrl":"https://EXAMPLE.invalid:443/rss/f.php?h=xy_9-F&t=12345678"},
   {"id":"b","iconUrl":"/rss/f.php?h=a"},
   {"id":"c","iconUrl":"f.php?h=b"},
   {"id":"d","iconUrl":"https://publisher.invalid/f.php?h=c"},
   {"id":"e","iconUrl":"/rss/admin.php?h=a"},
   {"id":"f"},
   {"id":"g","iconUrl":false}
  ]}`)
	})}
	subs, err := c.Subscriptions(t.Context())
	if err != nil || len(subs) != 7 {
		t.Fatalf("subscriptions: %v", err)
	}
	const prefix = "https://example.invalid/rss/f.php?h="
	for i, want := range []string{prefix + "xy_9-F&t=12345678", prefix + "a", prefix + "b", "", "", "", ""} {
		if subs[i].IconURL != want {
			t.Errorf("unexpected icon URL for subscription %d", i)
		}
	}
}

func TestFeedIconAnonymous(t *testing.T) {
	for _, kind := range []string{"image/png", "image/jpeg", "image/gif", "image/x-icon", "image/vnd.microsoft.icon"} {
		c := Client{endpoint: "http://localhost:8080/reader/api/greader.php", auth: "fixture", transport: fixture(func(w http.ResponseWriter, r *http.Request) {
			deadline, ok := r.Context().Deadline()
			if !ok || time.Until(deadline) > 5*time.Second || time.Until(deadline) <= 0 {
				t.Fatal("missing icon timeout")
			}
			if r.Method != "GET" || r.URL.String() != "http://localhost:8080/reader/f.php?h=123456789ab" || !strings.Contains(r.Header.Get("Accept"), kind) {
				t.Fatal("unexpected icon request")
			}
			for _, name := range []string{"Authorization", "Cookie", "Referer"} {
				if r.Header.Get(name) != "" {
					t.Fatalf("unexpected %s header", name)
				}
			}
			w.Header().Set("Content-Type", kind+"; charset=binary")
			writeReply(t, w, "image data")
		})}
		data, err := c.FeedIcon(t.Context(), "./f.php?h=123456789ab")
		if err != nil || string(data) != "image data" {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestBlockedFeedIcons(t *testing.T) {
	c := Client{endpoint: endpoint, transport: fixture(func(http.ResponseWriter, *http.Request) {
		t.Fatal("blocked request reached transport")
	})}
	for _, raw := range []string{
		"", "https://publisher.invalid/rss/f.php?h=x", "https://example.invalid:8000/rss/f.php?h=x",
		"http://example.invalid/rss/f.php?h=x", "file:///rss/f.php?h=x", "//publisher.invalid/rss/f.php?h=x",
		"https://private@example.invalid/rss/f.php?h=x", "/f.php?h=x", "/rss/../rss/f.php?h=x", "/rss/f%2ephp?h=x",
		"f.php?h=x#private", "f.php?h=", "f.php?h=0123456789ab", "f.php?h=x&h=y", "f.php?h=x&t=private",
		"f.php?h=x&extra=private", "f.php?h=x&t=1&t=2", "f.php?h=../admin", "f.php?h=x%26private",
	} {
		if _, err := c.FeedIcon(t.Context(), raw); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("accepted invalid URL or exposed URL data")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.FeedIcon(ctx, "f.php?h=valid"); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}

func TestFeedIconResponse(t *testing.T) {
	for _, tc := range []struct {
		kind            string
		status, size    int
		placeholder, ok bool
	}{
		{"image/png", 200, 256 << 10, false, true},
		{"image/png", 200, (256 << 10) + 1, false, false},
		{"image/png", 200, 0, false, false},
		{"image/svg+xml", 200, 20, false, false},
		{"image/x-icon", 200, 20, true, false},
		{"image/png", 302, 20, false, false},
		{"image/png", 401, 20, false, false},
	} {
		requests := 0
		c := Client{endpoint: endpoint, transport: fixture(func(w http.ResponseWriter, r *http.Request) {
			requests++
			w.Header().Set("Content-Type", tc.kind)
			if tc.placeholder {
				w.Header().Set("Content-Disposition", `attachment; filename="default_favicon.ico"`)
			}
			if tc.status == 302 {
				w.Header().Set("Location", "https://publisher.invalid/icon.png")
			}
			w.WriteHeader(tc.status)
			writeReply(t, w, strings.Repeat("x", tc.size))
		})}
		data, err := c.FeedIcon(t.Context(), "f.php?h=private")
		if requests != 1 || (err == nil) != tc.ok || (tc.ok && len(data) != tc.size) || errors.Is(err, ErrAuth) || (err != nil && strings.Contains(err.Error(), "private")) {
			t.Errorf("wrong icon response handling for %+v", tc)
		}
	}
}
