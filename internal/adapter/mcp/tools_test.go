package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// The knowledge-base, issue and link tools end to end, through the SDK
// client: every row of story 11's I/O matrix.

// checkTools checks the served tools: exactly these, each saying whether it
// only reads, and none that AD-14 keeps from agents.
func checkTools(t *testing.T, tools []*sdk.Tool) {
	t.Helper()
	read := []string{"org_list", "kb_list_folder", "kb_read_page", "kb_read_section", "kb_read_folder", "issue_list", "issue_get", "issue_list_linked_pages",
		"issue_read_section", "activity_list", "skill_list", "skill_get", "settings_read", "issue_timeline", "issue_today", "attribute_list", "search", "kb_list_templates", "trash_list"}
	write := []string{"kb_create_folder", "kb_create_page", "kb_update_page", "kb_rename_folder", "kb_rename_page",
		"kb_move_folder", "kb_move_page", "kb_set_folder_purpose", "kb_set_template", "kb_set_choices_done", "kb_set_ai_tag", "kb_link_page", "kb_update_section",
		"issue_update_section", "issue_check_criterion", "issue_create",
		"issue_create_many", "issue_set_title", "issue_set_status", "issue_set_type", "issue_set_priority", "issue_set_assignee", "issue_change_labels", "issue_set_due_date", "issue_reorder", "issue_claim", "issue_release", "issue_set_choices_done",
		"issue_set_parent", "issue_link", "issue_unlink", "issue_update_description", "issue_link_page",
		"issue_unlink_page", "kb_trash_page", "kb_trash_folder", "issue_trash", "trash_restore", "settings_set", "settings_clear", "settings_lock",
		"project_status_create", "project_status_rename", "project_status_set_waits", "project_status_reorder", "project_status_delete",
		"project_type_create", "project_type_rename", "project_type_reorder", "project_type_delete",
		"project_label_create", "project_label_rename", "project_label_delete",
		"issue_comment_add", "issue_comment_trash", "issue_comment_restore", "issue_set_attribute", "attribute_define", "attribute_rename",
		"attribute_set_options", "attribute_delete", "file_upload"}
	var got []string
	for _, tool := range tools {
		got = append(got, tool.Name)
		a := tool.Annotations
		if a == nil || a.ReadOnlyHint != slices.Contains(read, tool.Name) || a.OpenWorldHint == nil || *a.OpenWorldHint {
			t.Errorf("%s annotations = %+v", tool.Name, a)
		}
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil || tool.Description == "" || !strings.Contains(string(schema), `"additionalProperties":false`) {
			t.Errorf("%s: description %q, schema %s", tool.Name, tool.Description, schema)
		}
		if slices.Contains([]string{"issue_create", "issue_create_many", "issue_set_title"}, tool.Name) {
			var input struct {
				Properties map[string]json.RawMessage `json:"properties"`
			}
			if err := json.Unmarshal(schema, &input); err != nil {
				t.Fatal(err)
			}
			if tool.Name == "issue_create_many" {
				var array struct {
					Items struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"items"`
				}
				if err := json.Unmarshal(input.Properties["issues"], &array); err != nil {
					t.Fatal(err)
				}
				input.Properties = array.Items.Properties
			}
			var title struct {
				Description string `json:"description"`
			}
			if err := json.Unmarshal(input.Properties["title"], &title); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("issue title, at most %d characters", issues.MaxTitleLen)
			if title.Description != want {
				t.Errorf("%s title description = %q, want %q", tool.Name, title.Description, want)
			}
		}
	}
	want := slices.Concat(read, write)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
}

// space is one organization with a project, and an agent connected to it.
type space struct {
	*env
	t                      *testing.T
	cs                     *sdk.ClientSession
	token                  string
	org, ws, home, project string
	userID                 string
}

func newSpace(t *testing.T) *space {
	t.Helper()
	e := newEnv(t)
	e.exec(`UPDATE users SET username = 'Vipin', username_fold = 'vipin' WHERE user_id = ?`, org.RootUserID)
	orgID, wsID := e.createOrg("Acme")
	project := e.createProject(orgID, wsID, "Build", "BLD")
	_, raw := e.token("Claude Code")
	s := &space{env: e, t: t, org: orgID, ws: wsID, project: project, token: raw, userID: org.RootUserID,
		cs: e.mustConnect(raw, v2026, "claude-code")}
	s.home = s.ok("kb_list_folder", args{"workspaceId": wsID}).obj("folder").str("folderId")
	return s
}

type args map[string]any

// result is a tool's structured content.
type result map[string]any

func (r result) str(k string) string { s, _ := r[k].(string); return s }

func (r result) num(k string) int64 { f, _ := r[k].(float64); return int64(f) }

func (r result) obj(k string) result { m, _ := r[k].(map[string]any); return m }

func (r result) list(k string) (out []result) {
	l, _ := r[k].([]any)
	for _, v := range l {
		m, _ := v.(map[string]any)
		out = append(out, m)
	}
	return out
}

func (s *space) tool(name string, a args) *sdk.CallToolResult {
	s.t.Helper()
	if _, ok := a["orgId"]; !ok {
		a["orgId"] = s.org
	}
	res, err := s.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: a})
	if err != nil {
		s.t.Fatalf("%s: %v", name, err)
	}
	return res
}

func (s *space) ok(name string, a args) result {
	s.t.Helper()
	res := s.tool(name, a)
	if res.IsError {
		s.t.Fatalf("%s = %+v", name, res.StructuredContent)
	}
	return structured[result](s.t, res)
}

func (s *space) refused(code pipeline.Code, name string, a args) pipeline.Error {
	s.t.Helper()
	res := s.tool(name, a)
	e := structured[pipeline.Error](s.t, res)
	if !res.IsError || e.Code != code {
		s.t.Fatalf("%s = error %v, %+v; want %s", name, res.IsError, res.StructuredContent, code)
	}
	return e
}

func (s *space) folder(parent, name string) string {
	s.t.Helper()
	return s.ok("kb_create_folder", args{"parentId": parent, "name": name}).str("folderId")
}

func (s *space) page(folder, name, markdown string) string {
	s.t.Helper()
	return s.ok("kb_create_page", args{"folderId": folder, "name": name, "markdown": markdown}).str("pageId")
}

func (s *space) issue(title string) result {
	s.t.Helper()
	return s.ok("issue_create", args{"projectId": s.project, "title": title})
}

// user dispatches a command as the signed-in user.
func (s *space) user(name string, payload args) {
	s.t.Helper()
	payload["orgId"] = s.org
	s.dispatch(name, payload)
}

func (s *space) tagByUser(command, kind, id string) {
	s.t.Helper()
	s.user(command, args{"itemKind": kind, "itemId": id})
}

func (s *space) sql(query string, scan func(sc interface{ Scan(...any) error }), a ...any) {
	s.t.Helper()
	ctx := context.Background()
	if err := s.m.Read(ctx, pipeline.OrgFile(s.org), func(q sqlite.Querier) error {
		rows, err := q.QueryContext(ctx, query, a...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			scan(rows)
		}
		return rows.Err()
	}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *space) count(table string) (n int) {
	s.t.Helper()
	s.sql(`SELECT count(*) FROM `+table, func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&n) })
	return n
}

// versions lists "kind label" of an item's versions, oldest first.
func (s *space) versions(itemID string) (out []string) {
	s.t.Helper()
	s.sql(`SELECT kind, author_label FROM version WHERE item_id = ? ORDER BY number`,
		func(sc interface{ Scan(...any) error }) {
			var kind, label string
			_ = sc.Scan(&kind, &label)
			out = append(out, kind+" "+label)
		}, itemID)
	return out
}

type node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs"`
	Content []node         `json:"content"`
	Text    string         `json:"text"`
}

// tree is a stored page tree or issue description.
func (s *space) tree(query, id string) node {
	s.t.Helper()
	var raw string
	s.sql(query, func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&raw) }, id)
	var n node
	if err := json.Unmarshal([]byte(raw), &n); err != nil {
		s.t.Fatalf("tree %q: %v", raw, err)
	}
	return n
}

func (s *space) pageTree(id string) node {
	return s.tree(`SELECT content FROM page WHERE page_id = ?`, id)
}

// blocks maps each block's id to its type and own text.
func blocks(n node) map[string]string {
	out := map[string]string{}
	var walk func(n node) string
	walk = func(n node) string {
		text := n.Text
		for _, c := range n.Content {
			text += walk(c)
		}
		if id, ok := n.Attrs["id"].(string); ok {
			out[id] = n.Type + ":" + text
		}
		return text
	}
	walk(n)
	return out
}

// inline lists the nodes of a type anywhere in the tree.
func inline(n node, typ string) (out []node) {
	if n.Type == typ {
		out = append(out, n)
	}
	for _, c := range n.Content {
		out = append(out, inline(c, typ)...)
	}
	return out
}

// A status or type with issues is deleted once the call says where they go.
func TestMCPDeleteMovesIssues(t *testing.T) {
	s := newSpace(t)
	key := s.issue("Paint").str("key")
	for _, tc := range []struct{ kind, field string }{{"status", "statusId"}, {"type", "typeId"}} {
		t.Run(tc.kind, func(t *testing.T) {
			plural := map[string]string{"status": "statuses", "type": "types"}[tc.kind]
			used := s.ok("issue_get", args{"key": key}).str(tc.field)
			var other string
			for _, e := range s.ok("issue_list", args{"projectId": s.project}).list(plural) {
				if e.str("id") != used {
					other = e.str("id")
				}
			}
			del := args{"projectId": s.project, tc.field: used}
			if e := s.refused(pipeline.CodeConflict, "project_"+tc.kind+"_delete", del); e.Details["issues"] != float64(1) || e.Details["trashed"] != float64(0) {
				t.Fatalf("details = %v", e.Details)
			}
			del["moveTo"] = other
			s.ok("project_"+tc.kind+"_delete", del)
			if got := s.ok("issue_get", args{"key": key}).str(tc.field); got != other {
				t.Fatalf("moved to %s, want %s", got, other)
			}
		})
	}
}
