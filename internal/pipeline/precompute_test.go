package pipeline

import (
	"context"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// precomputeCmd records when its pure precomputation ran.
type precomputeCmd struct {
	testOrgCmd
	// beginsAtPrecompute is how many transactions had begun then.
	beginsAtPrecompute int
	precomputed        bool
}

func (c *precomputeCmd) Action() string { return "test.Precompute" }

// precomputeHook, when set, is called by every Precompute.
var precomputeHook func()

func (c *precomputeCmd) Precompute(context.Context) {
	c.precomputed = true
	if precomputeHook != nil {
		precomputeHook()
	}
	if precomputeStore != nil {
		precomputeStore.mu.Lock()
		c.beginsAtPrecompute = len(precomputeStore.begins)
		precomputeStore.mu.Unlock()
	}
}

var precomputeStore *fakeStore

func init() {
	Register("test.Precompute", access.RoleEditor, func(_ context.Context, _ Tx, _ access.Actor, c *precomputeCmd) (any, error) {
		return map[string]any{"precomputed": c.precomputed, "beginsBefore": c.beginsAtPrecompute}, nil
	})
}

func TestPrecomputeRunsBeforeTheTransaction(t *testing.T) {
	d, st, _ := setup(t)
	precomputeStore = st
	t.Cleanup(func() { precomputeStore = nil })
	res, err := d.Dispatch(context.Background(), env("test.Precompute", map[string]any{"org": orgID, "value": "x"}, root))
	if err != nil {
		t.Fatal(err)
	}
	if string(res) != `{"beginsBefore":0,"precomputed":true}` {
		t.Fatalf("result = %s", res)
	}
}

func TestPrecomputeNeverRunsForAnAnonymousActor(t *testing.T) {
	d, st, _ := setup(t)
	precomputeStore = st
	t.Cleanup(func() { precomputeStore = nil })
	ran := false
	precomputeHook = func() { ran = true }
	t.Cleanup(func() { precomputeHook = nil })
	_, err := d.Dispatch(context.Background(), env("test.Precompute", map[string]any{"org": orgID, "value": "x"}, access.Anonymous()))
	if code(err) != CodeUnauthenticated {
		t.Fatalf("err = %v, want unauthenticated", err)
	}
	if ran {
		t.Fatal("Precompute ran for an anonymous actor")
	}
}
