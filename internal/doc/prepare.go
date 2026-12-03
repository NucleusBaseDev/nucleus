package doc

import "context"

// Limit prepared ASTs as well as active parsing: a permit remains held until
// the caller has finished applying its command, preventing a queue of large
// prepared trees from accumulating while waiting for an organization writer.
var preparationSlots = make(chan struct{}, 2)

// MaxBulkPreparedBytes bounds total source retained by one prepared batch.
// Larger batches use the established transaction path.
const MaxBulkPreparedBytes = 8 << 20

// Separates the parse operation for deterministic contention tests.
var preparationParser = prepareMarkdown

type preparedKey struct{}
type preparedResult struct {
	parsed *parsedMarkdown
	err    error
}
type preparedSet map[string]preparedResult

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

func prepareMarkdownBatch(ctx context.Context, input []string, maxBytes int) (context.Context, func(), error) {
	select {
	case preparationSlots <- struct{}{}:
	case <-ctx.Done():
		return ctx, nil, ctx.Err()
	}
	release := func() { <-preparationSlots }
	completed := false
	defer func() {
		if !completed {
			release()
		}
	}()
	if maxBytes > 0 {
		total := 0
		for _, md := range input {
			if err := ctx.Err(); err != nil {
				return ctx, nil, err
			}
			if len(md) > maxBytes-total {
				// No new request-size rejection: use the legacy path.
				return ctx, nil, nil
			}
			total += len(md)
		}
	}
	cache := make(preparedSet, len(input))
	summaries := &summaryCollector{ctx: ctx}
	for _, md := range input {
		if err := ctx.Err(); err != nil {
			return ctx, nil, err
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
				return ctx, nil, summaries.err
			}
			if err := ctx.Err(); err != nil {
				return ctx, nil, err
			}
			parsed.summaries = summaries.values
			cache[md] = preparedResult{parsed: parsed}
		}
	}
	completed = true
	return context.WithValue(ctx, preparedKey{}, cache), release, nil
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
