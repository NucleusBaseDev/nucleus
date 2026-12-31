package pipeline

import (
	"context"
	"slices"
	"sync"
)

// ItemWritten is told of every command that succeeded on an item: the
// command's target, and each item it affects. A derived step only hears of
// items whose row changed; this one also hears of a file uploaded to an item,
// and of a write that left the item as it was. It runs last in the command's
// transaction, and never bumps a revision.
type ItemWritten interface {
	Written(ctx context.Context, tx Tx, c *Call, item ItemRef) error
}

var (
	writtenMu    sync.RWMutex
	writtenKinds = map[string][]ItemWritten{}
)

// RegisterWritten adds a step for the writes to an item kind.
func RegisterWritten(kind string, w ItemWritten) {
	writtenMu.Lock()
	defer writtenMu.Unlock()
	writtenKinds[kind] = append(writtenKinds[kind], w)
}

func writtenFor(kind string) []ItemWritten {
	writtenMu.RLock()
	defer writtenMu.RUnlock()
	return writtenKinds[kind]
}

func itemsWritten(ctx context.Context, tx Tx, c *Call, items []ItemRef) error {
	t := c.Command.Target()
	if target := (ItemRef{Kind: t.Kind, ID: t.ID}); !slices.Contains(items, target) {
		items = append(slices.Clone(items), target)
	}
	for _, it := range items {
		for _, w := range writtenFor(it.Kind) {
			if err := w.Written(ctx, tx, c, it); err != nil {
				return err
			}
		}
	}
	return nil
}
