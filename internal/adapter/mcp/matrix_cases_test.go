package mcp_test

import (
	"context"
	"encoding/json"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
)

// ---- the tables -------------------------------------------------------------

// payloadFn builds an operation's payload or arguments for one actor, fresh
// for each call where a call changes what the next would find.
type payloadFn func(f *fixture, a *actor) map[string]any

// cmdCase is a registered command through the web API.
type cmdCase struct {
	on level
	p  payloadFn
	// skip says why the web API never sends it; the reason is the test.
	skip string
	// expect overrides the model where the handler narrows the role (a
	// reset's scope).
	expect func(a *actor) outcome
	// offOK marks an operation on the KB that works while the KB is off: it
	// manages access or trash, or removes a link, and reads no content.
	offOK bool
}

// catalogEntry makes a fresh, unused status, type or label (as root) for a
// case that renames or deletes one.
func (f *fixture) catalogEntry(kind string) string {
	id := uuid.NewV7().String()
	p := map[string]any{"orgId": f.org, "projectId": f.project, kind + "Id": id, "name": f.uniq("E")}
	cmd := map[string]string{"status": issues.CmdCreateStatus, "type": issues.CmdCreateType, "label": issues.CmdCreateLabel}[kind]
	switch kind {
	case "status":
		p["category"] = "started"
	case "label":
		p["color"] = "jade"
	}
	f.as(rootActor(), cmd, p)
	return id
}

// catalogOrder is the project's current status or type ids, in order.
func (f *fixture) catalogOrder(kind string) []string {
	l, ok, err := f.isr.Issues(context.Background(), rootActor(), f.org, f.project, issues.ListQuery{}, "", 1)
	if err != nil || !ok {
		f.t.Fatalf("issues: %v %v", ok, err)
	}
	var ids []string
	if kind == "status" {
		for _, s := range l.Statuses {
			ids = append(ids, s.ID)
		}
	} else {
		for _, t := range l.Types {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// container makes a fresh project (in the fixture's workspace) or
// workspace as root, trashed when asked, for the container trash cases:
// the fixture's own must stay.
func (f *fixture) container(kind string, trashed bool) string {
	id := uuid.NewV7().String()
	if kind == "project" {
		f.root(issues.CmdCreateProject, map[string]any{"orgId": f.org, "projectId": id, "workspaceId": f.ws, "name": f.uniq("TP "), "keyPrefix": f.keyPrefix()})
	} else {
		f.root(org.CmdCreateWorkspace, map[string]any{"orgId": f.org, "workspaceId": id, "name": f.uniq("TW ")})
	}
	if trashed {
		f.root(history.CmdTrashItem, map[string]any{"orgId": f.org, "itemKind": kind, "itemId": id})
	}
	return id
}

// trashedOrg makes a fresh organization as root and moves it to the
// instance trash when asked.
func (f *fixture) trashedOrg(trashed bool) string {
	id := uuid.NewV7().String()
	f.root(org.CmdCreateOrg, map[string]any{"orgId": id, "name": f.uniq("TO ")})
	if trashed {
		f.root(org.CmdTrashOrg, map[string]any{"orgId": id})
	}
	return id
}

// comment adds a fresh comment by root on the fixture's issue.
func (f *fixture) comment() string {
	id := uuid.NewV7().String()
	f.root(issues.CmdAddComment, map[string]any{"orgId": f.org, "issueId": f.issue, "commentId": id, "markdown": "Root's note"})
	return id
}

// trashedComment adds a comment by root on the fixture's issue and trashes it.
func (f *fixture) trashedComment() string {
	id := f.comment()
	f.root(issues.CmdTrashComment, map[string]any{"orgId": f.org, "issueId": f.issue, "commentId": id})
	return id
}

// trashedPage trashes a fresh page as root, and is the payload that restores
// or purges it.
func (f *fixture) trashedPage() map[string]any {
	p := orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
	var t history.Trashed
	_ = json.Unmarshal(f.root(history.CmdTrashItem, p), &t)
	p["workspaceId"], p["trashUnitId"] = f.ws, t.TrashUnitID
	return p
}

// attribute deletes every custom attribute of the fixture's organization
// and workspace (the cap is 20), then defines a fresh text attribute on the
// workspace as root.
func (f *fixture) attribute() (id, name string) {
	for _, ws := range []string{"", f.ws} {
		l, _, err := f.isr.Attributes(context.Background(), rootActor(), f.org, ws)
		if err != nil {
			f.t.Fatal(err)
		}
		for _, d := range l.Attributes {
			p := map[string]any{"orgId": f.org, "attributeId": d.ID}
			if d.Level == issues.LevelWorkspace {
				p["workspaceId"] = d.ScopeID
			}
			f.root(issues.CmdDeleteAttribute, p)
		}
	}
	id, name = uuid.NewV7().String(), f.uniq("Attr ")
	f.root(issues.CmdDefineAttribute, map[string]any{"orgId": f.org, "workspaceId": f.ws, "attributeId": id, "name": name, "type": "text"})
	return id, name
}

// adminOrOwner is the outcome of trashing what root created: an Admin may,
// an Editor who did not create it may not (AD-4). What an Editor's own items
// allow is in trash_test.go.
func adminOrOwner(l level) func(a *actor) outcome {
	return func(a *actor) outcome {
		if a.roleOn(l) >= access.RoleAdmin {
			return allowed
		}
		if o := expect(a, l, access.RoleEditor); o != allowed {
			return o
		}
		return forbidden
	}
}

// ownDeletion is the outcome for an agent restoring what root trashed: only
// root's may. Another user's agent is refused where the user sees the
// deletion (shown), and learns nothing where they don't.
func ownDeletion(shown func(a *actor) bool) func(a *actor) outcome {
	return func(a *actor) outcome {
		if a.root {
			return allowed
		}
		if shown(a) {
			return forbidden
		}
		return notFound
	}
}

// rootOnly is the outcome where only root may act (another org, the
// instance trash).
func rootOnly(a *actor) outcome {
	if a.root {
		return allowed
	}
	return refused
}

// trashedAt is the outcome on a trashed container answering to level: a
// role there decides; without one the container is not visible.
func trashedAt(l level) func(a *actor) outcome {
	return func(a *actor) outcome {
		switch r := a.roleOn(l); {
		case r == access.RoleAdmin:
			return allowed
		case r >= access.RoleReadOnly:
			return forbidden
		}
		return notFound
	}
}

func orgPayload(f *fixture, more map[string]any) map[string]any {
	more["orgId"] = f.org
	return more
}

// readCase is a GET route of the web API.
type readCase struct {
	on   level
	path func(f *fixture) string
	// min is the role the read needs; Read-only when unset.
	min    access.Role
	stream bool
	offOK  bool // as cmdCase.offOK
}

// toolCase is an MCP tool: a read (Read-only on its level) or the command
// it runs, whose declared minimum role it inherits.
type toolCase struct {
	on      level
	command string // "" for a read
	args    payloadFn
	// expect overrides the model where the handler narrows the role.
	expect func(a *actor) outcome
	offOK  bool // as cmdCase.offOK
}

// joinCases is every topic's cases as one table. A name in two topics is a
// mistake that one map literal would not compile with.
func joinCases[C any](topics ...map[string]C) map[string]C {
	all := map[string]C{}
	for _, cases := range topics {
		for name, c := range cases {
			if _, ok := all[name]; ok {
				panic("matrix: two entries for " + name)
			}
			all[name] = c
		}
	}
	return all
}

func matrixCases() (map[string]cmdCase, map[string]readCase, map[string]toolCase) {
	cmds, tools := commandCases(), toolCases()
	cmds[issues.CmdReorder], tools["issue_reorder"] = orderCases()
	return cmds, readCases(), tools
}
