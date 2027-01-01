package freshrss

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestEndpoint(t *testing.T) {
	for raw, want := range map[string]string{
		" https://example.invalid/rss/ ":         endpoint,
		endpoint + "/":                           endpoint,
		"https://host.invalid/p/api/greader.php": "https://host.invalid/p/api/greader.php",
		"http://localhost:8080":                  "http://localhost:8080/api/greader.php",
		"http://127.0.0.1":                       "http://127.0.0.1/api/greader.php",
		"http://[::1]:8000/rss":                  "http://[::1]:8000/rss/api/greader.php",
	} {
		if got, err := Endpoint(raw); err != nil || got != want {
			t.Errorf("Endpoint(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	never := fixture(func(http.ResponseWriter, *http.Request) {
		t.Fatal("sent a request before validating endpoint")
	})
	for _, raw := range []string{
		"", "/rss", "https:///rss", "http://localhost.invalid", "http://10.0.0.1", "ftp://localhost",
		"https://private@example.invalid", endpoint + "?private", endpoint + "#private", "https://invalid:private",
	} {
		if _, err := Login(t.Context(), never, raw, "reader", "fixture"); err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("invalid endpoint was accepted or included in an error")
		}
	}
}

func TestBrowse(t *testing.T) {
	server := fixture(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "GoogleLogin auth=fixture" {
			t.Fatal("missing session")
		}
		switch r.URL.RequestURI() {
		case "/rss/api/greader.php/reader/api/0/subscription/list?output=json":
			writeReply(t, w, `{"subscriptions":[
				{"id":"feed/3","title":"Lake","url":"https://lake.example/rss","htmlUrl":"https://lake.example/dispatches/","categories":[{"id":"user/-/label/News","label":"News"}]},
				{"id":"feed/8","title":"No stories","url":false,"htmlUrl":42,"categories":[]}
			]}`)
		case "/rss/api/greader.php/reader/api/0/stream/contents/reading-list?c=42&n=2":
			writeReply(t, w, `{"items":[
				{"id":"41","title":"Pier","categories":["user/-/state/com.google/starred"],
				"author":"Ada; Jean","published":1760000000,"origin":{"streamId":"feed/3","title":"Lake"},
				"summary":{"content":"<p>Text</p>"},"canonical":[{"href":"https://example.org/pier"}],
				"alternate":[{"href":"https://example.org/other"}]},
				{"id":"40","content":{"content":"Older"},"alternate":[{"href":"https://example.org/older"}]}
			],"continuation":"40"}`)
		default:
			t.Fatal("unexpected browse request")
		}
	})
	c := Client{endpoint: endpoint, transport: server, auth: "fixture"}
	subs, err := c.Subscriptions(t.Context())
	want := []Subscription{
		{ID: "feed/3", Title: "Lake", Folder: "News", WebsiteURL: "https://lake.example/dispatches/", FeedURL: "https://lake.example/rss"},
		{ID: "feed/8", Title: "No stories"},
	}
	if err != nil || !reflect.DeepEqual(subs, want) {
		t.Fatalf("subscriptions = %+v, %v", subs, err)
	}
	page, err := c.ReadingList(t.Context(), 2, "42")
	expected := Page{Continuation: "40", Items: []Item{
		{ID: "41", Title: "Pier", Author: "Ada; Jean", Categories: []string{Starred}, Published: 1760000000,
			FeedID: "feed/3", FeedTitle: "Lake", HTML: "<p>Text</p>", URL: "https://example.org/pier"},
		{ID: "40", HTML: "Older", URL: "https://example.org/older"},
	}}
	if err != nil || !reflect.DeepEqual(page, expected) {
		t.Fatalf("page = %+v, %v", page, err)
	}
}

func TestBrowseErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		auth   bool
	}{
		{http.StatusUnauthorized, true},
		{http.StatusForbidden, true},
		{http.StatusBadRequest, false},
		{http.StatusServiceUnavailable, false},
		{http.StatusTemporaryRedirect, false},
		{http.StatusOK, false}, // wrong JSON shape
	} {
		requests := 0
		server := fixture(func(w http.ResponseWriter, r *http.Request) {
			requests++
			w.Header().Set("Location", "https://example.invalid/private")
			w.WriteHeader(tc.status)
			writeReply(t, w, `{"error":"private"}`)
		})
		c := Client{endpoint: endpoint, transport: server, auth: "fixture"}
		_, subErr := c.Subscriptions(t.Context())
		_, pageErr := c.ReadingList(t.Context(), 1, "")
		for _, err := range []error{subErr, pageErr} {
			if err == nil || errors.Is(err, ErrAuth) != tc.auth || strings.Contains(err.Error(), "private") {
				t.Errorf("unexpected browse error classification or unsafe message for HTTP %d", tc.status)
			}
		}
		if requests != 2 {
			t.Fatal("followed a redirect")
		}
	}
}

func TestRejectedLogin(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusBadRequest} {
		server := fixture(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
		if _, err := Login(t.Context(), server, endpoint, "reader", "fixture"); !errors.Is(err, ErrAuth) {
			t.Errorf("HTTP %d on login should request sign-in", status)
		}
	}
}
