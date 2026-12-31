// Package publicweb downloads untrusted web content separately from FreshRSS.
package publicweb

import (
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	MaxImageBytes = 5 << 20
	MaxHTMLBytes  = 2 << 20
)

// IsGlobalUnicast includes private, reserved and special-purpose networks.
// Only consider IPv6 addresses within the current global allocation.
// https://www.iana.org/assignments/iana-ipv4-special-registry/
// https://www.iana.org/assignments/iana-ipv6-special-registry/
var globalIPv6 = netip.MustParsePrefix("2000::/3")

var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.31.196.0/24"), netip.MustParsePrefix("192.52.193.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("192.175.48.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("2620:4f:8000::/48"),
	netip.MustParsePrefix("3ffe::/16"), netip.MustParsePrefix("3fff::/20"),
}

func publicIP(ip netip.Addr) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	if ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	for _, block := range special {
		if block.Contains(ip) {
			return false
		}
	}
	return true
}

// AllowedURL filters candidates locally. DNS is deferred until download.
func AllowedURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.HasSuffix(u.Host, ":") ||
		(u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		return publicIP(ip)
	}
	// Require a qualified DNS name, excluding ambiguous numeric addresses.
	dot := strings.LastIndexByte(host, '.')
	if dot <= 0 || strings.HasPrefix(host, ".") || strings.Contains(host, "..") ||
		strings.Trim(host[dot+1:], "0123456789") == "" || host == "home.arpa" {
		return false
	}
	for _, c := range host {
		alnum := c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
		if !alnum && c != '.' && c != '-' {
			return false
		}
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".lan", ".home", ".home.arpa", ".onion"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}

// Dialer.Control sees each resolved socket address immediately before connect.
// This also checks fallback addresses without a second DNS lookup.
func checkDestination(_ string, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil || target.Port() != 443 || !publicIP(target.Addr()) {
		return errors.New("blocked web destination")
	}
	return nil
}

var direct = &http.Transport{
	DialContext:            (&net.Dialer{Timeout: 8 * time.Second, Control: checkDestination}).DialContext,
	DisableKeepAlives:      true,
	DisableCompression:     true,
	TLSHandshakeTimeout:    8 * time.Second,
	MaxResponseHeaderBytes: 64 << 10,
}

type resource struct {
	limit int
	types []string
}

var (
	picture = resource{MaxImageBytes, []string{"image/png", "image/jpeg", "image/gif", "image/webp"}}
	page    = resource{MaxHTMLBytes, []string{"text/html", "application/xhtml+xml"}}
)

func FetchImage(ctx context.Context, rawURL string) ([]byte, error) {
	return picture.fetch(ctx, rawURL, direct)
}

// FetchHTML returns the original HTML bytes, without loading linked resources.
func FetchHTML(ctx context.Context, rawURL string) ([]byte, error) {
	return page.fetch(ctx, rawURL, direct)
}

// One direct HTTPS request, without redirects, cookies or account headers.
// Errors omit URLs because feed links can contain private parameters.
func (r resource) fetch(ctx context.Context, rawURL string, transport http.RoundTripper) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil || !AllowedURL(rawURL) {
		return nil, errors.New("blocked web URL")
	}
	req.Header.Set("Accept", strings.Join(r.types, ", "))
	resp, err := transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("web request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > int64(r.limit) {
		return nil, errors.New("invalid web response")
	}
	kind, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || !slices.Contains(r.types, kind) {
		return nil, errors.New("unsupported content type")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(r.limit)+1))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || len(data) == 0 || len(data) > r.limit {
		return nil, errors.New("invalid web response body")
	}
	return data, nil
}
