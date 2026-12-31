package freshrss

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

// Run the fixture entirely in memory, without a listener or a live account.
type fixture http.HandlerFunc

func (f fixture) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	f(w, r)
	if err := r.Body.Close(); err != nil {
		return nil, err
	}
	return w.Result(), nil
}

func writeReply(t *testing.T, w http.ResponseWriter, text string) {
	t.Helper()
	if _, err := io.WriteString(w, text); err != nil {
		t.Fatal(err)
	}
}

const endpoint = "https://example.invalid/rss/api/greader.php"

func TestReaderProtocol(t *testing.T) {
	const id = "tag:google.com,2005:reader/item/000000000000002a"
	const read = "user/-/state/com.google/read"
	const star = "user/-/state/com.google/starred"
	steps := []struct {
		path  string
		form  url.Values
		reply string
	}{
		{"/accounts/ClientLogin", url.Values{"Email": {"reader"}, "Passwd": {"a+b & c"}}, "SID=unused\nLSID=null\nAuth=fixture\n"},
		{"/reader/api/0/token", nil, "edit-fixture\n"},
		{"/reader/api/0/stream/contents/reading-list?n=2", nil, `{"items":[
			{"id":"tag:google.com,2005:reader/item/000000000000002b","title":"New"},
			{"id":"tag:google.com,2005:reader/item/000000000000002a","title":"Example"}
		],"continuation":"42"}`},
		{"/reader/api/0/stream/contents/reading-list?c=42&n=2", nil, `{"items":[
			{"id":"tag:google.com,2005:reader/item/0000000000000029","title":"Older","categories":["user/-/state/com.google/read"]}
		]}`},
		{"/reader/api/0/edit-tag", url.Values{"i": {id}, "T": {"edit-fixture"}, "a": {read}}, "OK"},
		{"/reader/api/0/edit-tag", url.Values{"i": {id}, "T": {"edit-fixture"}, "r": {read}}, "OK"},
		{"/reader/api/0/edit-tag", url.Values{"i": {id}, "T": {"edit-fixture"}, "a": {star}}, "OK"},
		{"/reader/api/0/edit-tag", url.Values{"i": {id}, "T": {"edit-fixture"}, "r": {star}}, "OK"},
	}
	step := 0
	server := fixture(func(w http.ResponseWriter, r *http.Request) {
		if step >= len(steps) {
			t.Fatal("unexpected extra request")
		}
		want := steps[step]
		auth := "GoogleLogin auth=fixture"
		if step == 0 {
			auth = ""
		}
		if r.URL.String() != endpoint+want.path || r.Header.Get("Authorization") != auth {
			t.Fatalf("step %d: unexpected URL or authorization", step)
		}
		if want.form != nil {
			if r.Method != "POST" || r.ParseForm() != nil || !reflect.DeepEqual(r.PostForm, want.form) {
				t.Fatalf("step %d: unexpected POST form", step)
			}
		} else if r.Method != "GET" {
			t.Fatalf("step %d: expected GET", step)
		}
		step++
		writeReply(t, w, want.reply)
	})
	ctx := t.Context()
	c, err := Login(ctx, server, endpoint+"/", "reader", "a+b & c")
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.ReadingList(ctx, 2, "")
	if err != nil || len(first.Items) != 2 || first.Items[1].ID != id || first.Continuation != "42" {
		t.Fatalf("unexpected first page: %+v, %v", first, err)
	}
	last, err := c.ReadingList(ctx, 2, first.Continuation)
	if err != nil || len(last.Items) != 1 || last.Items[0].Title != "Older" ||
		!reflect.DeepEqual(last.Items[0].Categories, []string{Read}) || last.Continuation != "" {
		t.Fatalf("unexpected last page: %+v, %v", last, err)
	}
	for _, flag := range []string{Read, Starred} {
		for _, on := range []bool{true, false} {
			if err := c.SetFlag(ctx, first.Items[1].ID, flag, on); err != nil {
				t.Fatal(err)
			}
		}
	}
	if step != len(steps) {
		t.Fatalf("got %d requests, want %d", step, len(steps))
	}
}

func TestEditNeedsAcknowledgement(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized} {
		c := Client{endpoint: endpoint, transport: fixture(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			if status == http.StatusUnauthorized {
				writeReply(t, w, "OK")
			}
		})}
		if err := c.SetFlag(t.Context(), "42", Read, true); err == nil {
			t.Errorf("accepted unacknowledged edit with HTTP %d", status)
		}
	}
}

func TestChangeSubscription(t *testing.T) {
	for _, action := range []string{"subscribe", "edit", "unsubscribe"} {
		sub := Subscription{ID: "feed/7", Title: "Journal", Folder: "Science & News"}
		if action == "subscribe" {
			sub.ID = "feed/https://example.invalid/rss"
		}
		c := &Client{endpoint: endpoint, token: "fixture", transport: fixture(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" || r.URL.Path != "/rss/api/greader.php/reader/api/0/subscription/edit" || r.FormValue("s") != sub.ID || r.FormValue("ac") != action || r.FormValue("T") != "fixture" {
				t.Fatal("incorrect subscription request")
			}
			if action != "unsubscribe" && (r.FormValue("t") != sub.Title || r.FormValue("a") != "user/-/label/"+sub.Folder) {
				t.Fatal("missing title or category")
			}
			writeReply(t, w, "OK")
		})}
		if err := c.ChangeSubscription(t.Context(), action, sub); err != nil {
			t.Fatal(err)
		}
	}
}
