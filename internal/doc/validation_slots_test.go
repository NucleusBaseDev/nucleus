package doc_test

import (
	"context"
	"errors"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

// Only large trees wait for a slot, and a waiter can give up.
func TestAcquireValidationBoundsLargeTreesOnly(t *testing.T) {
	large := doc.LargeDocumentBytes + 1
	var releases []func()
	for range 4 {
		release, err := doc.AcquireValidation(context.Background(), large)
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, release)
	}
	ctx, cancel := context.WithCancel(context.Background())
	release, err := doc.AcquireValidation(ctx, doc.LargeDocumentBytes)
	if err != nil {
		t.Fatalf("a small tree waited: %v", err)
	}
	release()
	cancel()
	if _, err := doc.AcquireValidation(ctx, large); !errors.Is(err, context.Canceled) {
		t.Fatalf("a fifth large tree = %v, want canceled", err)
	}
	for _, r := range releases {
		r()
	}
	release, err = doc.AcquireValidation(context.Background(), large)
	if err != nil {
		t.Fatal(err)
	}
	release()
}
