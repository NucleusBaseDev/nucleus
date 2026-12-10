package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// TestRootTokenEntryIsAudited: root's agent entering an organization through
// a tool is recorded once a day per token, before the tool answers (FR-12);
// listing organizations names none.
func TestRootTokenEntryIsAudited(t *testing.T) {
	e := newEnv(t)
	orgID, wsID := e.createOrg("Acme")
	project := e.createProject(orgID, wsID, "Build", "BLD")
	_, raw := e.token("agent")
	cs := e.mustConnect(raw, v2026, "codex")
	count := func() int {
		var n int
		e.query(pipeline.InstanceFile(), "SELECT count(*) FROM audit_log WHERE kind = 'root_org_access'", &n)
		return n
	}
	call(t, cs, map[string]any{})
	if n := count(); n != 0 {
		t.Fatalf("org_list recorded %d entries", n)
	}
	for range 2 {
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "issue_list", Arguments: map[string]any{"orgId": orgID, "projectId": project}})
		if err != nil || res.IsError {
			t.Fatalf("issue_list: %v %+v", err, res)
		}
	}
	if n := count(); n != 1 {
		t.Fatalf("root token entries = %d, want 1", n)
	}
}
