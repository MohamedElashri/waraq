package freshrss

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// FreshRSS serves icons from f.php?h=<hash>, with a timestamp for custom icons.
var iconQuery = regexp.MustCompile(`^h=[A-Za-z0-9_-]{1,11}(&t=[0-9]{1,20})?$`)

var iconTypes = []string{"image/png", "image/jpeg", "image/gif", "image/x-icon", "image/vnd.microsoft.icon"}

// Build the URL from the signed-in installation. Never accept arbitrary
// web resources or pass extra query parameters through to the icon cache.
func (c *Client) iconURL(raw string) string {
	if raw == "" || strings.Contains(raw, "#") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || !iconQuery.MatchString(u.RawQuery) {
		return ""
	}
	root, ok := strings.CutSuffix(c.endpoint, "/api/greader.php")
	if !ok {
		root = strings.TrimSuffix(c.endpoint, "/greader.php")
	}
	target, err := url.Parse(root + "/f.php")
	if err != nil || target.Host == "" || (target.Scheme != "https" && target.Scheme != "http") {
		return ""
	}
	if u.Scheme != "" || u.Host != "" {
		defaultPort := ":443"
		if target.Scheme == "http" {
			defaultPort = ":80"
		}
		if u.Scheme != target.Scheme || !strings.EqualFold(strings.TrimSuffix(u.Host, defaultPort), strings.TrimSuffix(target.Host, defaultPort)) {
			return ""
		}
	}
	switch u.EscapedPath() {
	case target.EscapedPath(), "f.php", "./f.php":
		target.RawQuery = u.RawQuery
		return target.String()
	}
	return ""
}

// FeedIcon uses a single anonymous request, even for an authenticated client.
// Revalidate the subscription URL because it can also come from the local cache.
func (c *Client) FeedIcon(ctx context.Context, rawURL string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target := c.iconURL(rawURL)
	if target == "" {
		return nil, errors.New("invalid FreshRSS icon URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, errors.New("invalid FreshRSS icon request")
	}
	req.Header.Set("Accept", strings.Join(iconTypes, ", "))
	resp, err := c.transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("could not fetch FreshRSS icon")
	}
	defer func() { _ = resp.Body.Close() }()
	const maxBytes = 256 << 10
	if resp.StatusCode != http.StatusOK || resp.ContentLength > maxBytes {
		return nil, errors.New("invalid FreshRSS icon response")
	}
	kind, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || !slices.Contains(iconTypes, kind) {
		return nil, errors.New("unsupported FreshRSS icon format")
	}
	// FreshRSS returns its generic placeholder with HTTP 200 on a miss.
	_, params, _ := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	if params["filename"] == "default_favicon.ico" {
		return nil, errors.New("FreshRSS icon unavailable")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || len(data) == 0 || len(data) > maxBytes {
		return nil, errors.New("invalid FreshRSS icon data")
	}
	return data, nil
}
