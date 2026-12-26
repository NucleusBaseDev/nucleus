package doc

import "context"

// LargeDocumentBytes is the size above which write validation and Markdown
// reads share capacity. Parsing a 2 MiB tree of small nodes takes about
// 30 MiB of heap. Smaller trees cost little and never wait.
const LargeDocumentBytes = 256 << 10

var validationSlots = make(chan struct{}, 4)

// AcquireValidation waits for capacity to parse a tree of size bytes until
// ctx ends. Hold the slot through rendering so the live tree stays counted.
func AcquireValidation(ctx context.Context, size int) (func(), error) {
	if size <= LargeDocumentBytes {
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case validationSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return func() { <-validationSlots }, nil
}

// CheckStoredStructure is CheckJSONStructure on a stored tree that is about to
// be prepared outside the writer. A large tree that preparation takes is left
// to it: preparation parses it under its own permit and reports the same
// error.
func CheckStoredStructure(old []byte) error {
	if len(old) > LargeDocumentBytes && len(old) <= MaxPreparedOldBytes {
		return nil
	}
	return CheckJSONStructure(old)
}
