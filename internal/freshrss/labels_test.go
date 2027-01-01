package freshrss

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestArticleLabelsSeparateFoldersAndTags(t *testing.T) {
	first := "tag:google.com,2005:reader/item/000000000000002a"
	second := "tag:google.com,2005:reader/item/000000000000002b"
	wantIDs := []string{first, second}
	c := Client{endpoint: endpoint, transport: fixture(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tag/list"):
			writeReply(t, w, `{"tags":[
				{"id":"user/-/label/Shared","type":"tag"},
				{"id":"user/-/label/Shared","type":"folder"},
				{"id":"user/-/label/Folder only","type":"folder"},
				{"id":"user/-/label/Research & notes","type":"tag"},
				{"id":"user/-/label/Empty","type":"tag"},
				{"id":"user/-/state/com.google/read"}
			]}`)
		case strings.HasSuffix(r.URL.Path, "/stream/items/ids"):
			switch r.URL.Query().Get("s") {
			case "user/-/label/Research & notes":
				if r.URL.Query().Get("c") == "" {
					writeReply(t, w, `{"itemRefs":[{"id":"42"}],"continuation":"42"}`)
				} else {
					writeReply(t, w, `{"itemRefs":[{"id":"43"}]}`)
				}
			case "user/-/label/Empty":
				writeReply(t, w, `{"itemRefs":[]}`)
			default:
				t.Fatal("looked up a folder or ambiguous label as a label stream")
			}
		case strings.HasSuffix(r.URL.Path, "/stream/items/contents"):
			if err := r.ParseForm(); err != nil || !slices.Equal(r.PostForm["i"], wantIDs) {
				t.Fatal("label disambiguation requested the wrong articles")
			}
			writeReply(t, w, fmt.Sprintf(`{"items":[
				{"id":%q,"categories":["user/-/label/Shared"]},
				{"id":%q,"categories":["user/-/label/Shared","user/-/state/com.google/read","user/-/label/Shared"]}
			]}`, first, second))
		default:
			t.Fatalf("unexpected request %q", r.URL.Path)
		}
	})}
	got, err := c.ArticleLabels(t.Context(), wantIDs)
	want := ArticleLabels{"Shared": {second: true}, "Empty": {}, "Research & notes": {first: true, second: true}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ArticleLabels = %v, %v, want %v", got, err, want)
	}
}

func TestArticleLabelMutationRequiresSelectedArticleReadback(t *testing.T) {
	first := "tag:google.com,2005:reader/item/000000000000002a"
	second := "tag:google.com,2005:reader/item/000000000000002b"
	ids := []string{first, second}
	for _, test := range []struct {
		name          string
		apply, create bool
		readback      string
	}{
		{name: "create and apply", apply: true, create: true},
		{name: "remove shared name"},
		{name: "incomplete acknowledgement", apply: true, readback: "omitted"},
		{name: "duplicate acknowledgement", apply: true, readback: "duplicate"},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := false
			name := "Shared"
			if test.create {
				name = "New"
			}
			c := Client{endpoint: endpoint, token: "fixture", transport: fixture(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/tag/list"):
					if test.create && !changed {
						writeReply(t, w, `{"tags":[{"id":"user/-/label/Shared","type":"folder"}]}`)
					} else {
						writeReply(t, w, fmt.Sprintf(`{"tags":[{"id":"user/-/label/Shared","type":"folder"},{"id":%q,"type":"tag"}]}`, articleLabelPrefix+name))
					}
				case strings.HasSuffix(r.URL.Path, "/edit-tag"):
					action := "r"
					if test.apply {
						action = "a"
					}
					if err := r.ParseForm(); err != nil || !slices.Equal(r.PostForm["i"], ids) ||
						r.PostForm.Get(action) != articleLabelPrefix+name || r.PostForm.Get("T") != "fixture" {
						t.Fatal("incorrect bulk label mutation")
					}
					changed = true
					writeReply(t, w, "OK")
				case strings.HasSuffix(r.URL.Path, "/stream/items/contents"):
					if err := r.ParseForm(); err != nil || !changed || !slices.Equal(r.PostForm["i"], ids) {
						t.Fatal("expected a separate readback of exactly the edited articles")
					}
					categories := `["user/-/label/Shared"]`
					if test.apply {
						categories = fmt.Sprintf(`["user/-/label/Shared",%q]`, articleLabelPrefix+name)
					}
					items := fmt.Sprintf(`{"id":%q,"categories":%s}`, first, categories)
					switch test.readback {
					case "":
						items += fmt.Sprintf(`,{"id":%q,"categories":%s}`, second, categories)
					case "duplicate":
						items += "," + items
					}
					writeReply(t, w, `{"items":[`+items+`]}`)
				default:
					t.Fatalf("unexpected request %q", r.URL.Path)
				}
			})}
			if err := c.SetArticleLabel(t.Context(), ids, name, test.apply, test.create); (err != nil) != (test.readback != "") {
				t.Fatalf("SetArticleLabel error = %v", err)
			}
		})
	}
}

func TestArticleLabelCreationValidatesName(t *testing.T) {
	c := Client{endpoint: endpoint, transport: fixture(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/tag/list") {
			t.Fatal("sent a label edit using an invalid name")
		}
		writeReply(t, w, `{"tags":[{"id":"user/-/label/News","type":"folder"}]}`)
	})}
	for name, want := range map[string]error{"News": ErrLabelFolderName, strings.Repeat("&", 39): ErrLabelNameLength} {
		if err := c.SetArticleLabel(t.Context(), []string{"42"}, name, true, true); !errors.Is(err, want) {
			t.Fatalf("SetArticleLabel error = %v, want %v", err, want)
		}
	}
}
