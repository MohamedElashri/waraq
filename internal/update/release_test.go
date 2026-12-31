package update

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestStableUpgrade(t *testing.T) {
	for _, test := range []struct {
		from, to string
		want     bool
	}{
		{"0.9.9", "0.10.0", true}, {"0.1.0", "0.1.1", true}, {"0.1.0", "1.0.0", true},
		{"0.10.1", "0.9.9", false}, {"1.0.0", "1.0.0", false}, {"dev", "1.0.0", false},
		{"0.1.0", "1.0.0-beta", false}, {"0.1.0", "0.02.0", false}, {"0.1.0", "1.0.0;echo", false},
	} {
		if (Release{Version: test.to}).NewerThan(test.from) != test.want {
			t.Errorf("upgrade %s to %s", test.from, test.to)
		}
	}
}

func TestLatest(t *testing.T) {
	hash := strings.Repeat("a", 64)
	valid := `{"tag_name":"v0.2.0","assets":[{"name":"waraq_0.2.0_amd64.deb","digest":"sha256:` + strings.Repeat("b", 64) + `"},{"name":"waraq-0.2.0-linux-amd64.tar.gz","digest":"sha256:` + hash + `"}]}`
	for _, test := range []struct {
		response   string
		status     int
		wantDigest string
		fail       bool
	}{
		{valid, 200, hash, false},
		{strings.Replace(valid, hash, "invalid", 1), 200, "", false},
		{strings.Replace(valid, "linux-amd64", "linux-arm64", 1), 200, "", false},
		{valid, 403, "", true}, {valid, 302, "", true},
		{`{"tag_name":"v1.0.0","prerelease":true}`, 200, "", true},
		{`{"tag_name":"v1.0.0","draft":true}`, 200, "", true},
		{`{"tag_name":"1.0.0"}`, 200, "", true},
		{valid + strings.Repeat(" ", 1<<20), 200, "", true},
		{"{", 200, "", true},
	} {
		got, err := Latest(t.Context(), roundTrip(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != latest || req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
				t.Error("unexpected release request")
			}
			return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.response))}, nil
		}))
		if (err != nil) != test.fail || !test.fail && got != (Release{"0.2.0", test.wantDigest}) {
			t.Errorf("status %d: release %+v, error %v", test.status, got, err)
		}
	}
}

func TestManaged(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "lib", "waraq")
	bin := filepath.Join(dir, "bin", "waraq")
	links := filepath.Join(home, ".local", "bin")
	for _, path := range []string{dir, links} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".version"), []byte("0.1.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if managed(home, bin, "0.1.0") {
		t.Fatal("missing installer link")
	}
	if err := os.Symlink(bin, filepath.Join(links, "waraq")); err != nil {
		t.Fatal(err)
	}
	if !managed(home, bin, "0.1.0") || managed(home, bin, "0.0.1") || managed(home, "/usr/bin/waraq", "0.1.0") {
		t.Fatal("wrong installation detected")
	}
	t.Setenv("HOME", home)
	if err := Restart("0.2.0"); err == nil || !strings.Contains(err.Error(), "installation changed") {
		t.Fatalf("restart should reject a changed installation before launching: %v", err)
	}
	if err := (Release{"0.2.0", strings.Repeat("a", 64)}).Install("0.1.0"); err == nil {
		t.Fatal("unmanaged binary eligible for update")
	}
}

func TestDailyCheck(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	now := time.Now()
	if !ShouldCheck(false, now) || ShouldCheck(false, now.Add(time.Hour)) || !ShouldCheck(false, now.Add(25*time.Hour)) || !ShouldCheck(true, time.Now()) {
		t.Fatal("automatic checks should run at most once in 24 hours")
	}
}
