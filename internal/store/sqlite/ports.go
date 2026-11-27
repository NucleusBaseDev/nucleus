package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Querier is what a port implementation runs SQL through: the write
// transaction of one file, or a read connection of one file.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// PortFactory builds a module's port bound to one transaction on one file.
// m is the file manager, for the AD-2 cross-file commands whose first step
// creates another file.
type PortFactory func(q Querier, file pipeline.FileRef, m *Manager) any

var (
	portsMu sync.RWMutex
	ports   = map[string]PortFactory{}
)

// RegisterPort registers the factory behind pipeline.Tx.Port(key). Port
// implementations call it from init; a module type-asserts the value to the
// port interface it defines.
func RegisterPort(key string, f PortFactory) {
	portsMu.Lock()
	defer portsMu.Unlock()
	if _, dup := ports[key]; dup {
		panic(fmt.Sprintf("sqlite: port %q registered twice", key))
	}
	ports[key] = f
}

func portFactory(key string) (PortFactory, bool) {
	portsMu.RLock()
	defer portsMu.RUnlock()
	f, ok := ports[key]
	return f, ok
}
