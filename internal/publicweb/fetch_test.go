package publicweb

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPublicDestinations(t *testing.T) {
	for _, host := range []string{
		"0.0.0.1", "10.1.2.3", "100.64.1.1", "127.0.0.1", "169.254.169.254",
		"172.31.0.1", "192.168.10.1", "192.0.0.1", "192.0.2.1", "198.18.0.1",
		"198.51.100.1", "203.0.113.1", "224.1.2.3", "240.1.2.3", "255.255.255.255",
		"::", "::1", "::ffff:127.0.0.1", "::ffff:100.64.1.1", "64:ff9b::a00:1",
		"fc00::1", "fe80::1", "2001::1", "2001:db8::1", "2002::1", "3fff::1", "4000::1",
	} {
		address := net.JoinHostPort(host, "443")
		if AllowedURL("https://"+address+"/photo") || checkDestination("", address, nil) == nil {
			t.Errorf("accepted special-use host %s", host)
		}
	}
	for _, address := range []string{"1.1.1.1:443", "[2606:4700:4700::1111]:443"} {
		if !AllowedURL("https://"+address+"/photo") || checkDestination("", address, nil) != nil {
			t.Errorf("rejected public host %s", address)
		}
	}
	for _, address := range []string{"1.1.1.1:80", "example.org:443", "[2606:4700:4700::1111%eth0]:443"} {
		if checkDestination("", address, nil) == nil {
			t.Errorf("allowed unexpected socket address %s", address)
		}
	}
}

type fixture func(*http.Request) (*http.Response, error)

func (f fixture) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestBlockedURLsDoNotReachTransport(t *testing.T) {
	transport := fixture(func(*http.Request) (*http.Response, error) {
		t.Fatal("blocked URL reached transport")
		return nil, nil
	})
	for _, raw := range []string{
		"http://example.org/a", "file:///a", "data:image/png,raw", "qrc:/file", "//example.org/a",
		"https://name@example.org/a", "https://example.org:/a", "https://example.org:8443/a",
		"https://localhost", "https://host", "https://test.LOCALHOST./a", "https://printer.local",
		"https://printer.local..", "https://node.home.arpa/a", "https://[fe80::1%25eth0]/",
		"https://127.1/a", "https://127.00.00.01/a", "https://node.\uFF4Cocal/a",
	} {
		for _, r := range []resource{picture, page} {
			if _, err := r.fetch(t.Context(), raw, transport); err == nil {
				t.Errorf("accepted %q", raw)
			}
		}
	}
}

func TestAnonymousRequests(t *testing.T) {
	const raw = "https://cdn.example.org/picture?size=small"
	for _, tc := range []struct {
		r      resource
		accept string
	}{
		{picture, "image/png, image/jpeg, image/gif, image/webp"},
		{page, "text/html, application/xhtml+xml"},
	} {
		transport := fixture(func(req *http.Request) (*http.Response, error) {
			deadline, ok := req.Context().Deadline()
			if !ok || time.Until(deadline) > 12*time.Second || req.URL.String() != raw || req.Method != "GET" {
				t.Fatal("unexpected web request or missing deadline")
			}
			if len(req.Header) != 1 || req.Header.Get("Accept") != tc.accept || req.URL.User != nil {
				t.Fatal("expected only an Accept header and no credentials")
			}
			return nil, errors.New(raw)
		})
		if _, err := tc.r.fetch(t.Context(), raw, transport); err == nil || strings.Contains(err.Error(), raw) {
			t.Fatal("missing error or URL exposed in error")
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := tc.r.fetch(ctx, raw, transport); !errors.Is(err, context.Canceled) {
			t.Fatal("missing cancellation")
		}
	}
}

func TestHTMLCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := FetchHTML(ctx, "https://example.org/article"); !errors.Is(err, context.Canceled) {
		t.Fatal("HTML fetch ignored cancellation")
	}
}

type responseTest struct {
	kind                 string
	status, length, size int
	ok                   bool
}

func TestImageResponse(t *testing.T) {
	checkResponses(t, picture, []responseTest{
		{"image/png", 200, -1, MaxImageBytes, true},
		{"image/jpeg; charset=binary", 200, 8, 8, true},
		{"image/gif", 200, -1, 7, true},
		{"image/webp", 200, -1, 8, true},
		{"image/png", 302, -1, 8, false},
		{"image/png", 404, -1, 8, false},
		{"image/svg+xml", 200, -1, 8, false},
		{"text/html", 200, -1, 8, false},
		{"", 200, -1, 8, false},
		{"image/png", 200, 0, 0, false},
		{"image/png", 200, MaxImageBytes + 1, 1, false},
		{"image/png", 200, -1, MaxImageBytes + 1, false},
	})
}

func TestHTMLResponse(t *testing.T) {
	checkResponses(t, page, []responseTest{
		{"text/html; charset=UTF-8", 200, -1, 2 << 20, true},
		{"application/xhtml+xml", 200, 8, 8, true},
		{"text/html", 302, -1, 8, false},
		{"text/html", 404, -1, 8, false},
		{"application/json", 200, -1, 8, false},
		{"image/png", 200, -1, 8, false},
		{"text/plain", 200, -1, 8, false},
		{"", 200, -1, 8, false},
		{"text/html", 200, 0, 0, false},
		{"text/html", 200, (2 << 20) + 1, 1, false},
		{"text/html", 200, -1, (2 << 20) + 1, false},
	})
}

func checkResponses(t *testing.T, r resource, tests []responseTest) {
	t.Helper()
	for _, tc := range tests {
		calls := 0
		transport := fixture(func(req *http.Request) (*http.Response, error) {
			calls++
			h := make(http.Header)
			h.Set("Content-Type", tc.kind)
			h.Set("Location", "https://example.org/next")
			return &http.Response{StatusCode: tc.status, Header: h, ContentLength: int64(tc.length),
				Body: io.NopCloser(strings.NewReader(strings.Repeat("x", tc.size)))}, nil
		})
		data, err := r.fetch(t.Context(), "https://cdn.example.org/item", transport)
		if calls != 1 || (err == nil) != tc.ok || (tc.ok && len(data) != tc.size) || (!tc.ok && data != nil) {
			t.Errorf("response %+v: %d calls, %d bytes, %v", tc, calls, len(data), err)
		}
	}
}
