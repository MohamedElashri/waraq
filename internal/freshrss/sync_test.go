package freshrss

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestFlagIDsRetry(t *testing.T) {
	const prefix = "tag:google.com,2005:reader/item/"
	attempts := 0
	server := fixture(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/rss/api/greader.php"+api+"stream/items/ids" || q.Get("n") != strconv.Itoa(idPageSize) {
			t.Fatal("wrong ID request")
		}
		switch {
		case q.Get("s") == "user/-/state/com.google/reading-list" && q.Get("xt") == Read && q.Get("c") == "":
			attempts++
			// A second try must restart the whole snapshot.
			writeReply(t, w, fmt.Sprintf(`{"itemRefs":[{"id":"%d"}]}`, attempts))
		case q.Get("s") == Starred && !q.Has("xt") && q.Get("c") == "":
			writeReply(t, w, `{"itemRefs":[{"id":"9007199254740993"}],"continuation":"42"}`)
		case q.Get("s") == Starred && !q.Has("xt") && q.Get("c") == "42":
			if attempts == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			writeReply(t, w, `{"itemRefs":[{"id":"9007199254740993"},{"id":"42"}]}`)
		default:
			t.Fatal("unexpected stream or continuation")
		}
	})
	c := Client{endpoint: endpoint, transport: server}
	if u, s, err := c.FlagIDs(t.Context()); err == nil || u != nil || s != nil {
		t.Fatal("returned partial snapshot after failure on second page")
	}
	u, s, err := c.FlagIDs(t.Context())
	wantUnread := map[string]bool{prefix + "0000000000000002": true}
	wantStarred := map[string]bool{prefix + "0020000000000001": true, prefix + "000000000000002a": true}
	if err != nil || !maps.Equal(u, wantUnread) || !maps.Equal(s, wantStarred) {
		t.Fatalf("unexpected retry result: %v %v %v", u, s, err)
	}
}

func TestInvalidIDPages(t *testing.T) {
	for name, body := range map[string]string{
		"missing":   `{}`,
		"malformed": `{"itemRefs":[{}]}`,
		"overflow":  `{"itemRefs":[{"id":"18446744073709551616"}]}`,
		"zero":      `{"itemRefs":[{"id":"0"}]}`,
		"cycle":     `{"itemRefs":[{"id":"3"}],"continuation":"3"}`,
		"limited":   `{"itemRefs":[` + strings.Repeat(`{"id":"1"},`, idPageSize-1) + `{"id":"1"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			server := fixture(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if calls > 3 {
					t.Fatal("did not detect continuation cycle")
				}
				if name == "cycle" && calls == 2 {
					writeReply(t, w, `{"itemRefs":[{"id":"2"}],"continuation":"2"}`)
					return
				}
				writeReply(t, w, body)
			})
			c := Client{endpoint: endpoint, transport: server}
			if u, s, err := c.FlagIDs(t.Context()); err == nil || u != nil || s != nil {
				t.Fatal("accepted invalid page")
			}
		})
	}
}

func TestItemsBatch(t *testing.T) {
	ids := make([]string, itemBatchSize+1)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
	}
	calls := 0
	server := fixture(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/rss/api/greader.php"+api+"stream/items/contents" || r.ParseForm() != nil {
			t.Fatal("wrong contents request")
		}
		batch := r.PostForm["i"]
		calls++
		if calls%2 == 1 {
			if !slices.Equal(batch, ids[:itemBatchSize]) {
				t.Fatal("wrong first batch")
			}
			writeReply(t, w, `{"items":[{"id":"1","categories":[],"content":{"content":"Retained"}}]}`)
			return
		}
		if !slices.Equal(batch, ids[itemBatchSize:]) {
			t.Fatal("wrong second batch")
		}
		if calls == 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		writeReply(t, w, fmt.Sprintf(`{"items":[{"id":"%s","categories":["%s"]}]}`, batch[0], Starred))
	})
	c := Client{endpoint: endpoint, transport: server}
	if got, err := c.Items(t.Context(), ids); err == nil || got != nil {
		t.Fatal("failed batch exposed partial result")
	}
	got, err := c.Items(t.Context(), ids)
	if err != nil || len(got) != 2 || got[0].HTML != "Retained" || got[1].ID != ids[itemBatchSize] || !slices.Equal(got[1].Categories, []string{Starred}) {
		t.Fatalf("unexpected batch result: %+v %v", got, err)
	}
}

func TestInvalidItemBatches(t *testing.T) {
	for _, body := range []string{
		`{"items":[{"id":"1"}]}`,
		`{"items":[{"id":"2","categories":[]}]}`,
		`{"items":[],"continuation":"2"}`,
	} {
		server := fixture(func(w http.ResponseWriter, r *http.Request) { writeReply(t, w, body) })
		c := Client{endpoint: endpoint, transport: server}
		if got, err := c.Items(t.Context(), []string{"1"}); err == nil || got != nil {
			t.Fatal("accepted invalid batch")
		}
	}
}
