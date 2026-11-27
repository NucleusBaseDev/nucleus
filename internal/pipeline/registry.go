package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// entry is one registered command.
type entry struct {
	name    string
	minRole access.Role
	decode  func(payload json.RawMessage) (Command, error)
	run     func(ctx context.Context, tx Tx, actor access.Actor, cmd Command) (any, error)
}

var (
	regMu    sync.RWMutex
	registry = map[string]*entry{}
)

// Register adds a command to the registry with the minimum role its action
// requires (AD-4). Modules call it from init with an unexported handler. It
// panics on a duplicate name or a name that differs from the command's Action.
func Register[T any, PT interface {
	*T
	Command
}](name string, minRole access.Role, h Handler[PT]) {
	if got := PT(new(T)).Action(); got != name {
		panic(fmt.Sprintf("pipeline: Register(%q): command Action() is %q", name, got))
	}
	e := &entry{
		name:    name,
		minRole: minRole,
		decode: func(payload json.RawMessage) (Command, error) {
			pt := PT(new(T))
			if len(bytes.TrimSpace(payload)) == 0 {
				return pt, nil
			}
			dec := json.NewDecoder(bytes.NewReader(payload))
			dec.DisallowUnknownFields()
			if err := dec.Decode(pt); err != nil {
				return nil, Errorf(CodeValidation, "invalid payload for %s: %v", name, err)
			}
			if _, err := dec.Token(); !errors.Is(err, io.EOF) {
				return nil, Errorf(CodeValidation, "invalid payload for %s: data after the JSON value", name)
			}
			return pt, nil
		},
		run: func(ctx context.Context, tx Tx, actor access.Actor, cmd Command) (any, error) {
			return h(ctx, tx, actor, cmd.(PT))
		},
	}
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := registry[name]; dup {
		panic(fmt.Sprintf("pipeline: command %q registered twice", name))
	}
	registry[name] = e
}

func lookup(name string) (*entry, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	e, ok := registry[name]
	return e, ok
}

// Registered is a registry entry as seen by generators such as the AD-26
// permission matrix.
type Registered struct {
	Name    string
	MinRole access.Role
}

// Public reports whether anonymous actors may run the command (sign-in and
// root setup only).
func (r Registered) Public() bool { return r.MinRole == access.RolePublic }

// Lookup returns the registry entry for name, if registered.
func Lookup(name string) (Registered, bool) {
	e, ok := lookup(name)
	if !ok {
		return Registered{}, false
	}
	return Registered{Name: e.name, MinRole: e.minRole}, true
}

// Commands lists every registered command, sorted by name.
func Commands() []Registered {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]Registered, 0, len(registry))
	for _, e := range registry {
		out = append(out, Registered{Name: e.name, MinRole: e.minRole})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
