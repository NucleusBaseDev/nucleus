package doc

import "context"

// Limit prepared ASTs as well as active parsing: a permit remains held until
// the caller has finished applying its command, preventing a queue of large
// prepared trees from accumulating while waiting for an organization writer.
var preparationSlots = make(chan struct{}, 2)

// Separates the parse operation for deterministic contention tests.
var preparationParser = prepareMarkdown

type preparedKey struct{}
type preparedResult struct {
	parsed *parsedMarkdown
	err    error
}
type preparedSet map[string]preparedResult

// PrepareMarkdown creates a request-scoped cache of checked, parsed documents.
// Parsing itself cannot be interrupted; ctx controls waiting for capacity and
// cancellation before parsing. Call release after applying the command.
func PrepareMarkdown(ctx context.Context, md string) (context.Context, func(), error) {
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
	if err := ctx.Err(); err != nil {
		return ctx, nil, err
	}
	cache := make(preparedSet, 1)
	if err := CheckMarkdown(md); err != nil {
		cache[md] = preparedResult{err: err}
	} else {
		cache[md] = preparedResult{parsed: preparationParser(md)}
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
