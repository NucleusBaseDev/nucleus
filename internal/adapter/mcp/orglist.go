package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"uuid"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// org_list: the organizations the user can see, with their workspaces and
// projects. Pages are cut by a byte budget (AD-18); an organization or a
// workspace split across pages repeats on the next one.

const (
	// orgListBudget is the most bytes one page's JSON takes (a page always
	// holds at least one entry).
	orgListBudget = 32 << 10
	// maxCursorLen bounds a cursor; the budget reserves room for one.
	maxCursorLen = 200
	// projectBatch is how many projects are read at a time.
	projectBatch = 100
)

var orgListTool = &sdk.Tool{
	Name:  "org_list",
	Title: "List organizations",
	Description: "List the organizations you can access, each with its workspaces {id, name, kbEnabled} " +
		"and their projects {id, name, keyPrefix}. Results are paginated: while the result has a nextCursor, " +
		"call again with it as cursor. An organization or workspace split across pages appears on each.",
	InputSchema: json.RawMessage(`{"type":"object","properties":{"cursor":{"type":"string",` +
		`"description":"nextCursor of the previous page; omit for the first page"}},"additionalProperties":false}`),
	Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: new(false)},
}

type listProject struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	KeyPrefix string `json:"keyPrefix"`
}

type listWorkspace struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	KBEnabled bool          `json:"kbEnabled"`
	Projects  []listProject `json:"projects"`
}

type listOrg struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Workspaces []*listWorkspace `json:"workspaces"`
}

type orgListResult struct {
	Orgs       []*listOrg `json:"orgs"`
	NextCursor string     `json:"nextCursor,omitempty"`
}

// listCursor is where the next page starts: in Org, at Workspace ("" for its
// first), after the project After ("" for the workspace's first).
type listCursor struct {
	Org       string `json:"o"`
	Workspace string `json:"w,omitempty"`
	After     string `json:"a,omitempty"`
}

func (c listCursor) encode() string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func badCursor() error {
	return pipeline.Errorf(pipeline.CodeValidation,
		"cursor is not one org_list returned, or what it points at is gone; call again without a cursor").
		WithDetails(map[string]any{"reason": "cursor"})
}

func validID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id.String() == s && id[6]>>4 == 7
}

func decodeCursor(s string) (listCursor, error) {
	var c listCursor
	if s == "" {
		return c, nil
	}
	if len(s) > maxCursorLen {
		return c, badCursor()
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || strictJSON(b, &c) != nil {
		return c, badCursor()
	}
	if !validID(c.Org) || (c.Workspace != "" && !validID(c.Workspace)) ||
		(c.After != "" && (c.Workspace == "" || !validID(c.After))) {
		return c, badCursor()
	}
	return c, nil
}

// strictJSON decodes exactly one JSON value with no unknown field.
func strictJSON(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("data after the JSON value")
	}
	return nil
}

func (a *adapter) orgList(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
	t, ok := tokenFrom(ctx)
	if !ok {
		return toolError(pipeline.Errorf(pipeline.CodeUnauthenticated, "no access token")), nil
	}
	var args struct {
		Cursor string `json:"cursor"`
	}
	if raw := bytes.TrimSpace(req.Params.Arguments); len(raw) > 0 {
		if err := strictJSON(raw, &args); err != nil {
			return toolError(badArguments("arguments must be {cursor?: string}: %v", err)), nil
		}
	}
	return toolResult(a.listPage(ctx, t, clientName(req), args.Cursor)), nil
}

// page collects one page of org_list within the byte budget.
type page struct {
	out  orgListResult
	size int
}

func newPage() *page {
	empty := `{"orgs":[],"nextCursor":""}`
	return &page{out: orgListResult{Orgs: []*listOrg{}}, size: len(empty) + maxCursorLen}
}

// jsonLen is v's encoded size plus the comma that may precede it.
func jsonLen(v any) int {
	b, _ := json.Marshal(v)
	return len(b) + 1
}

// add appends one entry: a project, or a workspace without projects (pr nil),
// or an organization without workspaces (ws nil). The organization and
// workspace it belongs to are added with it when the page does not end with
// them. It is false, adding nothing, when the entry would overrun the budget
// of a page that already holds one.
func (p *page) add(o org.OrgDetail, ws *org.Workspace, pr *issues.Project) bool {
	var lo *listOrg
	if n := len(p.out.Orgs); n > 0 && p.out.Orgs[n-1].ID == o.ID {
		lo = p.out.Orgs[n-1]
	}
	var lw *listWorkspace
	if lo != nil && ws != nil {
		if n := len(lo.Workspaces); n > 0 && lo.Workspaces[n-1].ID == ws.ID {
			lw = lo.Workspaces[n-1]
		}
	}
	grow := 0
	var newOrg *listOrg
	if lo == nil {
		newOrg = &listOrg{ID: o.ID, Name: o.Name, Workspaces: []*listWorkspace{}}
		grow += jsonLen(newOrg)
	}
	var newWS *listWorkspace
	if ws != nil && lw == nil {
		newWS = &listWorkspace{ID: ws.ID, Name: ws.Name, KBEnabled: ws.KBEnabled, Projects: []listProject{}}
		grow += jsonLen(newWS)
	}
	var lp listProject
	if pr != nil {
		lp = listProject{ID: pr.ID, Name: pr.Name, KeyPrefix: pr.KeyPrefix}
		grow += jsonLen(lp)
	}
	if len(p.out.Orgs) > 0 && p.size+grow > orgListBudget {
		return false
	}
	p.size += grow
	if newOrg != nil {
		lo = newOrg
		p.out.Orgs = append(p.out.Orgs, lo)
	}
	if newWS != nil {
		lw = newWS
		lo.Workspaces = append(lo.Workspaces, lw)
	}
	if pr != nil {
		lw.Projects = append(lw.Projects, lp)
	}
	return true
}

func (p *page) cut(at listCursor) orgListResult {
	p.out.NextCursor = at.encode()
	return p.out
}

// listPage reads from cursor until the budget is full or nothing is left, as
// the token's agent actor: every read is filtered by access (AD-4).
func (a *adapter) listPage(ctx context.Context, t org.TokenInfo, client, cursor string) (orgListResult, error) {
	from, err := decodeCursor(cursor)
	if err != nil {
		return orgListResult{}, err
	}
	actor := t.Actor(client, "")
	orgs, err := a.org.Orgs(ctx, actor)
	if err != nil {
		return orgListResult{}, err
	}
	if from.Org != "" {
		i := slices.IndexFunc(orgs, func(o org.OrgSummary) bool { return o.ID == from.Org })
		if i < 0 {
			return orgListResult{}, badCursor()
		}
		orgs = orgs[i:]
	}
	r := orgReads{
		org: func(orgID string) (org.OrgDetail, bool, error) { return a.org.Org(ctx, actor, orgID) },
		projects: func(orgID, workspaceID, after string) (issues.ProjectList, bool, error) {
			return a.issues.Projects(ctx, actor, orgID, workspaceID, after, projectBatch)
		},
	}
	p := newPage()
	for _, o := range orgs {
		cut, err := r.addOrg(p, o.ID, from)
		if err != nil {
			return orgListResult{}, err
		}
		if cut != nil {
			return p.cut(*cut), nil
		}
	}
	return p.out, nil
}

// orgReads are the reads of one org_list call. They share its one actor, which
// looks up each grant's containers once.
type orgReads struct {
	org      func(orgID string) (org.OrgDetail, bool, error)
	projects func(orgID, workspaceID, after string) (issues.ProjectList, bool, error)
}

// addOrg adds an organization's entries from the cursor's workspace on. It
// returns where the next page starts when they don't all fit.
func (r orgReads) addOrg(p *page, orgID string, from listCursor) (*listCursor, error) {
	d, ok, err := r.org(orgID)
	if err != nil || !ok {
		return nil, err
	}
	workspaces := d.Workspaces
	resumeAfter := ""
	if orgID == from.Org && from.Workspace != "" {
		i := slices.IndexFunc(workspaces, func(w org.Workspace) bool { return w.ID == from.Workspace })
		if i < 0 {
			return nil, badCursor()
		}
		workspaces, resumeAfter = workspaces[i:], from.After
	}
	if len(workspaces) == 0 && !p.add(d, nil, nil) {
		return &listCursor{Org: orgID}, nil
	}
	for _, ws := range workspaces {
		cut, err := r.addWorkspace(p, d, ws, resumeAfter)
		if err != nil || cut != nil {
			return cut, err
		}
		resumeAfter = ""
	}
	return nil, nil
}

// addWorkspace is addOrg for one workspace: its projects after the one given.
func (r orgReads) addWorkspace(p *page, d org.OrgDetail, ws org.Workspace, after string) (*listCursor, error) {
	// A workspace resumed after a project was listed already.
	listed := after != ""
	for {
		l, ok, err := r.projects(d.ID, ws.ID, after)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		for _, pr := range l.Projects {
			if !p.add(d, &ws, &pr) {
				return &listCursor{Org: d.ID, Workspace: ws.ID, After: after}, nil
			}
			after, listed = pr.ID, true
		}
		if l.NextCursor == "" {
			break
		}
	}
	if !listed && !p.add(d, &ws, nil) {
		return &listCursor{Org: d.ID, Workspace: ws.ID}, nil
	}
	return nil, nil
}
