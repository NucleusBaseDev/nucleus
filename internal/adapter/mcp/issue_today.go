package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// issue_today.

func (a *adapter) listToday(ctx context.Context, c call, in struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
	Cursor      string `json:"cursor"`
}) (any, error) {
	actor := c.token.Actor(c.client, c.agent)
	_, ok, err := a.org.Org(ctx, actor, in.OrgID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound("organization")
	}
	l, ok, err := a.issues.Today(ctx, actor, in.OrgID, in.WorkspaceID, in.Cursor, issueBatch, todayHistory(a.history.As(actor, in.OrgID)))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound("scope")
	}
	cutToday(&l)
	return l, nil
}

// cutToday keeps what fits the page, group after group. A group cut short,
// even to nothing, has its own cursor to the rest.
func cutToday(l *issues.TodayList) {
	page := budget{limit: listBudget}
	for k, item := range l.Items {
		if !page.take(item) {
			l.NextCursor = l.CursorAfter(k - 1)
			l.Items = l.Items[:k]
			break
		}
	}
	for _, g := range []*issues.TodayIssues{l.NeedsYou, l.AgentsAtWork} {
		if g == nil {
			continue
		}
		for k, item := range g.Items {
			if !page.take(item) {
				g.Cut(k)
				break
			}
		}
	}
	if l.Changed == nil {
		return
	}
	for k, c := range l.Changed.Items {
		if !page.take(c) {
			l.Changed.Cut(k)
			break
		}
	}
}

func (a *adapter) addIssueTodayTool(s *sdk.Server) {
	add(s, "issue_today", "List today's issues", "What waits for your user today, in the projects they can read. items: open issues assigned to them, "+
		"due today or overdue. needsYou: issues in a status that waits for a person, theirs or unassigned. agentsAtWork: claimed issues, with "+
		"the claim. changed: pages and issues that someone else or an agent changed since they last looked. An issue is in one group only. "+
		"Reading this doesn't count as their visit. Omit workspaceId for all workspaces. Each group has a count (dueCount for items) and its own "+
		"nextCursor: pass it as cursor, with the same scope, to go on with that group; the other groups are then null.", reads,
		[]param{orgIDParam, text("workspaceId", "optional workspace id"), text("cursor", "a group's nextCursor from an earlier page")},
		a.listToday)
}

// todayHistory gives issues what Today shows from the activity, through
// history's reader, which applies the activity access rule.
func todayHistory(v history.Viewer) issues.TodayHistory {
	return issues.TodayHistory{
		Changed: func(ctx context.Context, workspaceID string, since time.Time) ([]issues.TodayChange, bool, error) {
			items, partial, err := v.ChangedItems(ctx, workspaceID, since)
			out := make([]issues.TodayChange, len(items))
			for k, it := range items {
				out[k] = issues.TodayChange{ItemKind: it.Item.Kind, ItemID: it.Item.ID, ItemName: it.Name, Changes: it.Changes,
					Last: issues.TodayLastChange{At: it.Last.At, ActorID: it.Last.ActorID, ActorLabel: it.Last.ActorLabel, ActorKind: it.Last.ActorKind,
						Client: it.Last.Client, Command: it.Last.Command, Action: it.Last.Action, ChangedFields: it.Last.ChangedFields, Changes: it.Last.Changes}}
			}
			return out, partial, err
		},
		StatusSince: v.StatusSince,
	}
}
