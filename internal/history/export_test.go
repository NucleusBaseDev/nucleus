package history

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// InsertForTest stores a version holding s directly, for states no command
// can produce yet (a status deleted since).
func InsertForTest(ctx context.Context, tx pipeline.Tx, kind, itemID string, s pipeline.Snapshot) (Version, error) {
	return insert(ctx, port(tx), access.Actor{}, pipeline.ItemRef{Kind: kind, ID: itemID}, KindSave, "test", "Test", s)
}
