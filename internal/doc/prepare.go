package doc

import (
	"bytes"
	"context"
)

// Limit prepared ASTs as well as active parsing: a permit remains held until
// the caller has finished applying its command, preventing a queue of large
// prepared trees from accumulating while waiting for an organization writer.
var preparationSlots = make(chan struct{}, 2)

// acquirePreparationHook is nil in production and coordinates integration tests.
var acquirePreparationHook func()

// MaxBulkPreparedBytes bounds total source retained by one prepared batch.
// Bulk issue creation refuses more, so no batch is parsed under the write lock.
const MaxBulkPreparedBytes = 8 << 20

// MaxPreparedOldBytes is the existing stored document size limit. Oversized
// legacy rows retain the original validation path rather than being refused.
const MaxPreparedOldBytes = 2 << 20

// Separates the parse operation for deterministic contention tests.
var preparationParser = prepareMarkdown

type preparedKey struct{}
type preparedResult struct {
	parsed *parsedMarkdown
	err    error
}
type preparedSet map[string]preparedResult

type preparedOldKey struct{}
type preparedOld struct {
	raw  []byte
	tree *Doc
	err  error
}

// oldPreparationHook is nil in production and allows deterministic tests.
var oldPreparationHook func()

// summaryCollector records request-local syntax. Identical fragments share
// parsing while each conversion resolves references afresh.
type summaryCollector struct {
	ctx    context.Context
	values map[string]*parsedInline
	err    error
}

func (c *summaryCollector) collect(s string) {
	if c.err != nil {
		return
	}
	if c.err = c.ctx.Err(); c.err != nil {
		return
	}
	if c.values == nil {
		c.values = make(map[string]*parsedInline)
	}
	if _, ok := c.values[s]; !ok {
		c.values[s] = parseInlineMarkdown(s)
	}
}

// PrepareMarkdown creates a request-scoped cache of checked, parsed documents.
// Parsing itself cannot be interrupted; ctx controls waiting for capacity and
// cancellation before parsing. Call release after applying the command.
func PrepareMarkdown(ctx context.Context, md string) (context.Context, func(), error) {
	return prepareMarkdownBatch(ctx, []string{md}, 0)
}

// PrepareMarkdownBatch prepares a bounded batch while retaining one permit
// through its final transaction. Over-limit batches keep their original path.
func PrepareMarkdownBatch(ctx context.Context, input []string) (context.Context, func(), error) {
	return prepareMarkdownBatch(ctx, input, MaxBulkPreparedBytes)
}

// AcquirePreparation bounds retained source, parsed trees and old snapshots.
func AcquirePreparation(ctx context.Context) (func(), error) {
	if acquirePreparationHook != nil {
		acquirePreparationHook()
	}
	select {
	case preparationSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return func() { <-preparationSlots }, nil
}

func prepareMarkdownBatch(ctx context.Context, input []string, maxBytes int) (context.Context, func(), error) {
	release, err := AcquirePreparation(ctx)
	if err != nil {
		return ctx, nil, err
	}
	completed := false
	defer func() {
		if !completed {
			release()
		}
	}()
	prepared, err := prepareMarkdownBatchHeld(ctx, input, maxBytes)
	if err != nil {
		return ctx, nil, err
	}
	if prepared == nil {
		return ctx, nil, nil
	}
	completed = true
	return prepared, release, nil
}

// PrepareMarkdownWithOld runs while the caller holds a preparation permit.
// Old content is copied in a completed probe, never during canonicalization.
func PrepareMarkdownWithOld(ctx context.Context, md string, old []byte, captured bool) (context.Context, error) {
	if captured {
		if err := ctx.Err(); err != nil {
			return ctx, err
		}
		if oldPreparationHook != nil {
			oldPreparationHook()
		}
		if err := ctx.Err(); err != nil {
			return ctx, err
		}
		tree, err := ParseJSON(old)
		if canceled := ctx.Err(); canceled != nil {
			return ctx, canceled
		}
		ctx = context.WithValue(ctx, preparedOldKey{}, &preparedOld{raw: old, tree: tree, err: err})
	}
	return prepareMarkdownBatchHeld(ctx, []string{md}, 0)
}

// ParsePreparedOld reuses a prepared tree only when its original stored bytes
// exactly match the bytes read in the final transaction.
func ParsePreparedOld(ctx context.Context, old []byte) (*Doc, error) {
	prepared, _ := ctx.Value(preparedOldKey{}).(*preparedOld)
	if prepared != nil && bytes.Equal(prepared.raw, old) {
		return prepared.tree, prepared.err
	}
	return ParseJSON(old)
}

func prepareMarkdownBatchHeld(ctx context.Context, input []string, maxBytes int) (context.Context, error) {
	if maxBytes > 0 {
		total := 0
		for _, md := range input {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if len(md) > maxBytes-total {
				// No new request-size rejection: use the legacy path.
				return nil, nil
			}
			total += len(md)
		}
	}
	cache := make(preparedSet, len(input))
	summaries := &summaryCollector{ctx: ctx}
	for _, md := range input {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, exists := cache[md]; exists {
			continue
		}
		if err := CheckMarkdown(md); err != nil {
			cache[md] = preparedResult{err: err}
		} else {
			parsed := preparationParser(md)
			collectReachableSummaries(parsed.root, summaries)
			if summaries.err != nil {
				return nil, summaries.err
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			parsed.summaries = summaries.values
			cache[md] = preparedResult{parsed: parsed}
		}
	}
	return context.WithValue(ctx, preparedKey{}, cache), nil
}

// ConvertPreparedWithWarnings resolves references and preserves IDs against
// current transactional state while reusing the request's main parse.
func ConvertPreparedWithWarnings(ctx context.Context, old *Doc, md string, r Resolver) (*Doc, []string, error) {
	cache, _ := ctx.Value(preparedKey{}).(preparedSet)
	if prepared, ok := cache[md]; ok {
		if prepared.err != nil {
			return nil, nil, prepared.err
		}
		return replaceParsedWithWarnings(old, prepared.parsed, r)
	}
	return ConvertWithWarnings(old, md, r)
}

// preparedOrParsed is md's parse from the request's prepared cache, or a
// fresh one after the Markdown limits.
func preparedOrParsed(ctx context.Context, md string) (*parsedMarkdown, error) {
	if ctx != nil {
		cache, _ := ctx.Value(preparedKey{}).(preparedSet)
		if prepared, ok := cache[md]; ok {
			return prepared.parsed, prepared.err
		}
	}
	if err := CheckMarkdown(md); err != nil {
		return nil, err
	}
	return prepareMarkdown(md), nil
}
