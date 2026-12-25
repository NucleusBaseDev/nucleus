package mcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestConnectListToolsAndOrgList(t *testing.T) {
	e := newEnv(t)
	orgID, wsID := e.createOrg("Vipin's space")
	p1 := e.createProject(orgID, wsID, "Build", "BLD")
	p2 := e.createProject(orgID, wsID, "Life", "LIFE")
	other, _ := e.createOrg("Second")
	_, raw := e.token("Claude Code")

	for _, rev := range revisions {
		t.Run(rev, func(t *testing.T) {
			cs := e.mustConnect(raw, rev, "claude-code")
			init := cs.InitializeResult()
			// Tools only, without listChanged: no prompts, resources or logging.
			caps, err := json.Marshal(init.Capabilities)
			if err != nil || init.ServerInfo.Name != "nucleus" || init.ServerInfo.Version != "test" || string(caps) != `{"tools":{}}` {
				t.Fatalf("server %+v, capabilities %s, %v", init.ServerInfo, caps, err)
			}
			tools, err := cs.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			checkTools(t, tools.Tools)
			res := call(t, cs, map[string]any{})
			if res.IsError {
				t.Fatalf("org_list = %+v", res.StructuredContent)
			}
			checkOrgs(t, structured[orgs](t, res), orgID, wsID, other, p1, p2)
			// The same JSON is there as text, for clients without structured content.
			text, ok := res.Content[0].(*sdk.TextContent)
			var fromText orgs
			if !ok || json.Unmarshal([]byte(text.Text), &fromText) != nil || len(fromText.Orgs) != 2 {
				t.Fatalf("content = %+v", res.Content)
			}
			// Arguments may be omitted.
			if res := call(t, cs, nil); res.IsError {
				t.Fatalf("no arguments = %+v", res.StructuredContent)
			}
		})
	}
	// Reads create no version (and nothing else in the org file).
	var versions, items, results int
	e.query(pipeline.OrgFile(orgID), `SELECT (SELECT count(*) FROM version), (SELECT count(*) FROM version_item),
		(SELECT count(*) FROM command_results WHERE name <> 'issues.CreateProject')`, &versions, &items, &results)
	if versions != 0 || items != 0 || results != 0 {
		t.Fatalf("versions = %d, version items = %d, other results = %d", versions, items, results)
	}
}

// checkOrgs: the first organization with its workspace and its two projects,
// then the other one, without projects.
func checkOrgs(t *testing.T, got orgs, orgID, wsID, other, p1, p2 string) {
	t.Helper()
	if len(got.Orgs) != 2 || got.Orgs[0].ID != orgID || got.Orgs[0].Name != "Vipin's space" || got.Orgs[1].ID != other || got.NextCursor != "" {
		t.Fatalf("orgs = %+v", got)
	}
	ws := got.Orgs[0].Workspaces
	if len(ws) != 1 || ws[0].ID != wsID || ws[0].Name != "Vipin's space" || !ws[0].KBEnabled || len(ws[0].Projects) != 2 ||
		ws[0].Projects[0].ID != p1 || ws[0].Projects[0].Name != "Build" || ws[0].Projects[0].KeyPrefix != "BLD" || ws[0].Projects[1].ID != p2 {
		t.Fatalf("workspaces = %+v", ws)
	}
	if p := got.Orgs[1].Workspaces[0].Projects; p == nil || len(p) != 0 {
		t.Fatalf("empty projects = %#v", p)
	}
}

// A client of an older revision negotiates 2025-11-25.
func TestOlderClientNegotiates(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("Old")
	h := map[string][]string{
		"Content-Type": {"application/json"}, "Accept": {"application/json, text/event-stream"},
		"Authorization": {"Bearer " + raw},
	}
	r := e.post("/mcp", h, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"old","version":"1"}}}`)
	if r.status != 200 || !strings.Contains(r.body, `"protocolVersion":"2025-11-25"`) {
		t.Fatalf("initialize = %d %s", r.status, r.body)
	}
	if r := e.post("/mcp", mcpHeaders("2025-06-18", "Authorization", "Bearer "+raw), legacyCall); r.status != 400 {
		t.Fatalf("an unserved revision = %d %s", r.status, r.body)
	}
}

func TestAttribution(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE users SET username = 'Vipin', username_fold = 'vipin' WHERE user_id = ?`, org.RootUserID)
	_, raw := e.token("Claude Code")
	auth := "Bearer " + raw

	expect := func(what, label string) {
		t.Helper()
		lines := e.toolLines()
		if len(lines) == 0 {
			t.Fatalf("%s: no tool line", what)
		}
		l := lines[len(lines)-1]
		if l.ActorLabel != label || l.ActorID != org.RootUserID || l.Tool != "org_list" || l.Outcome != "ok" || l.RequestID == "" {
			t.Errorf("%s: line = %+v, want label %q", what, l, label)
		}
	}

	// 2026-07-28 sends clientInfo with every request.
	call(t, e.mustConnect(raw, v2026, "claude-code"), nil)
	expect("2026 client", "Vipin (claude-code)")
	// 2025-11-25 sends it only on initialize, which stateless mode does not
	// keep: the token's name labels the call.
	call(t, e.mustConnect(raw, v2025, "claude-code"), nil)
	expect("2025 client", "Vipin (Claude Code)")

	for what, c := range map[string]struct{ info, label string }{
		"no clientInfo":  {"", "Vipin (Claude Code)"},
		"empty name":     {`{"name":"","version":"1"}`, "Vipin (Claude Code)"},
		"unsafe name":    {`{"name":"  cur\u0000so` + "\u202e" + `r\n ","version":"1"}`, "Vipin (cursor)"},
		"very long name": {`{"name":"` + strings.Repeat("x", 300) + `","version":"1"}`, "Vipin (" + strings.Repeat("x", 80) + ")"},
	} {
		if r := e.post("/mcp", mcpHeaders(v2026, "Authorization", auth), modernCall(c.info)); r.status != 200 || strings.Contains(r.body, `"isError":true`) {
			t.Fatalf("%s = %d %s", what, r.status, r.body)
		}
		expect(what, c.label)
	}
	if n := len(e.toolLines()); n != 6 {
		t.Errorf("%d tool lines for 6 calls", n)
	}
}

// Requests share one MCP server; each still acts as its own token.
func TestConcurrentTokensKeepTheirOwnActor(t *testing.T) {
	e := newEnv(t)
	e.createOrg("A")
	_, one := e.token("one")
	_, two := e.token("two")
	var wg sync.WaitGroup
	const n = 20
	for i := range n {
		token := []string{one, two}[i%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := e.callWith(token); r.status != 200 {
				t.Errorf("call = %d %s", r.status, r.body)
			}
		}()
	}
	wg.Wait()
	count := map[string]int{}
	for _, l := range e.toolLines() {
		count[l.ActorLabel]++
	}
	if count["root (one)"] != n/2 || count["root (two)"] != n/2 {
		t.Fatalf("labels = %v", count)
	}
}

func TestBodyIsCapped(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"org_list","arguments":{"cursor":"` +
		strings.Repeat("a", 48<<20) + `"}}}`
	// The transport refuses it before any tool runs, so it is no tool error.
	r := e.post("/mcp", mcpHeaders(v2025, "Authorization", "Bearer "+raw), body)
	if r.status != 413 || strings.Contains(r.body, "too_large") {
		t.Fatalf("oversized = %d %.200s", r.status, r.body)
	}
	if lines := e.toolLines(); len(lines) != 0 {
		t.Errorf("a tool ran: %+v", lines)
	}
}

// No request holds a stream open (no listChanged), so shutdown never waits.
func TestNoLongLivedStreams(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	h := mcpHeaders(v2026, "Authorization", "Bearer "+raw)
	h["Mcp-Method"] = []string{"subscriptions/listen"}
	delete(h, "Mcp-Name")
	start := time.Now()
	r := e.post("/mcp", h, `{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"notifications":{"toolsListChanged":true,"promptsListChanged":true,"resourcesListChanged":true},`+
		`"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`)
	if r.status != 200 || time.Since(start) > 5*time.Second {
		t.Fatalf("listen = %d after %s: %s", r.status, time.Since(start), r.body)
	}
}

func TestToolErrors(t *testing.T) {
	e := newEnv(t)
	_, raw := e.token("t")
	for _, rev := range revisions {
		cs := e.mustConnect(raw, rev, "c")
		for what, c := range map[string]struct {
			args   any
			reason string
		}{
			"bad cursor":       {map[string]any{"cursor": "nonsense"}, "cursor"},
			"long cursor":      {map[string]any{"cursor": strings.Repeat("a", 5000)}, "cursor"},
			"foreign cursor":   {map[string]any{"cursor": "eyJvIjoiMDE5OGM5YTAtMDAwMC03MDAwLTgwMDAtMDAwMDAwMDAwMGFhIn0"}, "cursor"},
			"unknown argument": {map[string]any{"limit": 3}, "arguments"},
			"wrong type":       {map[string]any{"cursor": 7}, "arguments"},
			"not an object":    {[]int{1}, "arguments"},
		} {
			before := len(e.toolLines())
			res := call(t, cs, c.args)
			got := structured[pipeline.Error](t, res)
			if !res.IsError || got.Code != pipeline.CodeValidation || got.Message == "" || got.Details["reason"] != c.reason {
				t.Errorf("%s %s = %v %+v", rev, what, res.IsError, got)
				continue
			}
			var asText pipeline.Error
			if text, ok := res.Content[0].(*sdk.TextContent); !ok || json.Unmarshal([]byte(text.Text), &asText) != nil || asText.Code != got.Code {
				t.Errorf("%s %s content = %+v", rev, what, res.Content)
			}
			lines := e.toolLines()
			if len(lines) != before+1 || lines[before].Outcome != "validation" || lines[before].Error != "" {
				t.Errorf("%s %s lines = %+v", rev, what, lines[before:])
			}
		}
		before := len(e.toolLines())
		if _, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "org_delete"}); err == nil {
			t.Errorf("%s: unknown tool ran", rev)
		}
		if lines := e.toolLines(); len(lines) != before+1 || lines[before].Tool != "org_delete" || lines[before].Outcome != "validation" {
			t.Errorf("%s unknown tool lines = %+v", rev, lines[before:])
		}
	}
}

// A panic in a tool is recovered: the client gets an AD-18 error, the log the
// stack, and the server lives.
func TestToolPanicIsRecovered(t *testing.T) {
	e := newEnvWith(t, options{password: rootPassword, noIssues: true})
	e.createOrg("A")
	_, raw := e.token("t")
	for _, rev := range revisions {
		cs := e.mustConnect(raw, rev, "c")
		for range 2 {
			res := call(t, cs, nil)
			got := structured[pipeline.Error](t, res)
			if !res.IsError || got.Code != pipeline.CodeUnavailable || got.Message != "internal error" {
				t.Fatalf("%s = %v %+v", rev, res.IsError, got)
			}
		}
	}
	logs := e.logs.String()
	lines := e.toolLines()
	if !strings.Contains(logs, `"msg":"panic"`) || !strings.Contains(logs, `"stack":`) || len(lines) != 4 || lines[0].Outcome != "unavailable" {
		t.Fatalf("lines = %+v", lines)
	}
}
