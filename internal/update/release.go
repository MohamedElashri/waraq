// Package update checks Waraq's public releases without using account credentials.
package update

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const Releases = "https://github.com/MohamedElashri/waraq/releases"
const latest = "https://api.github.com/repos/MohamedElashri/waraq/releases/latest"

type Release struct {
	Version string
	Digest  string
}

var stable = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func numbers(v string) []uint64 {
	if !stable.MatchString(v) {
		return nil
	}
	var parts []uint64
	for _, part := range strings.Split(v, ".") {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil
		}
		parts = append(parts, n)
	}
	return parts
}

func (r Release) NewerThan(current string) bool {
	from := numbers(current)
	return from != nil && slices.Compare(numbers(r.Version), from) > 0
}

func Latest(ctx context.Context, transport http.RoundTripper) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latest, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", "Waraq")
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Release{}, errors.New("release check failed")
	}
	var data struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct{ Name, Digest string }
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || len(body) == 1<<20 || json.Unmarshal(body, &data) != nil {
		return Release{}, errors.New("invalid release response")
	}
	version, ok := strings.CutPrefix(data.Tag, "v")
	if !ok || data.Draft || data.Prerelease || numbers(version) == nil {
		return Release{}, errors.New("expected a stable release")
	}
	r := Release{Version: version}
	for _, asset := range data.Assets {
		if asset.Name == "waraq-"+version+"-linux-amd64.tar.gz" {
			digest, ok := strings.CutPrefix(asset.Digest, "sha256:")
			if b, err := hex.DecodeString(digest); ok && err == nil && len(b) == 32 {
				r.Digest = strings.ToLower(digest)
			}
		}
	}
	return r, nil
}
