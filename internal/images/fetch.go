// Package images handles untrusted article images separately from FreshRSS.
package images

import (
	"context"

	"waraq/internal/publicweb"
)

// MaxBytes is the per-image download limit.
const MaxBytes = publicweb.MaxImageBytes

func AllowedURL(rawURL string) bool {
	return publicweb.AllowedURL(rawURL)
}

func Fetch(ctx context.Context, rawURL string) ([]byte, error) {
	return publicweb.FetchImage(ctx, rawURL)
}
