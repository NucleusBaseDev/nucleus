package pipeline

import (
	"context"
	"encoding/json"
	"time"
)

// Store opens write transactions. It is implemented by store/sqlite.
type Store interface {
	// Begin opens the one write transaction for file. It serializes with every
	// other writer of that file (BEGIN IMMEDIATE on its single write
	// connection). An unknown org returns a `not_found` *Error.
	Begin(ctx context.Context, file FileRef) (Tx, error)
}

// Tx is a write transaction on exactly one database file (AD-2). It cannot
// reach any other file.
type Tx interface {
	// File is the file this transaction writes.
	File() FileRef
	// LookupResult returns the stored result for commandID, if any (AD-13).
	LookupResult(ctx context.Context, commandID string) (StoredResult, bool, error)
	// SaveResult stores a command's result in this file (AD-13).
	SaveResult(ctx context.Context, r StoredResult) error
	// Port returns the module port registered under key, bound to this
	// transaction, or nil. A module type-asserts it to its own interface.
	Port(key string) any
	Commit() error
	Rollback() error
}

// StoredResult is what Dispatch keeps per command_id for replay (AD-13).
type StoredResult struct {
	CommandID   string
	Name        string
	PayloadHash string
	Result      json.RawMessage
	Inverse     json.RawMessage
	CreatedAt   time.Time
}

type ctxKey int

const requestIDKey ctxKey = 1

// WithRequestID returns ctx carrying the adapter's request id for logging.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

// RequestID returns the request id carried by ctx, or "".
func RequestID(ctx context.Context) string {
	s, _ := ctx.Value(requestIDKey).(string)
	return s
}
