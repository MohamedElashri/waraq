package images

import (
	"context"
	"errors"
	"testing"
)

func TestImagePolicy(t *testing.T) {
	if MaxBytes != 5<<20 || !AllowedURL("https://example.org/a.png") || AllowedURL("https://localhost/a.png") {
		t.Fatal("unexpected image download policy")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Fetch(ctx, "https://example.org/a.png"); !errors.Is(err, context.Canceled) {
		t.Fatal("image fetch ignored cancellation")
	}
}
