package mcp

import (
	"context"
	"slices"
	"strconv"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The issue and link tools (FR-59): each wraps issues' and links' commands
// and queries. Descriptions are converted by issues, never here.
// One file holds each topic, issue_*.go: a function per tool, and what
// it runs.

func (a *adapter) addIssueTools(s *sdk.Server) {
	a.addIssueTodayTool(s)
	a.addIssueListTool(s)
	a.addIssueGetTool(s)
	a.addIssueListLinkedPagesTool(s)
	a.addIssueCreateTool(s)
	a.addIssueCreateManyTool(s)
	a.addIssueSetTitleTool(s)
	a.addIssueSetStatusTool(s)
	a.addIssueSetTypeTool(s)
	a.addIssueSetPriorityTool(s)
	a.addIssueSetAssigneeTool(s)
	a.addIssueChangeLabelsTool(s)
	a.addIssueSetDueDateTool(s)
	a.addIssueSetParentTool(s)
	a.addIssueReorderTool(s)
	a.addIssueClaimTool(s)
	a.addIssueReleaseTool(s)
	a.addIssueSetChoicesDoneTool(s)
	a.addIssueLinkTool(s)
	a.addIssueUnlinkTool(s)
	a.addIssueUpdateDescriptionTool(s)
	a.addIssueReadSectionTool(s)
	a.addIssueUpdateSectionTool(s)
	a.addIssueCheckCriterionTool(s)
	a.addIssueLinkPageTool(s)
	a.addIssueUnlinkPageTool(s)
}

type issueEntry struct {
	Key       string `json:"key"`
	IssueID   string `json:"issueId"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	Status    string `json:"status,omitempty"`
	StatusID  string `json:"statusId"`
	Type      string `json:"type,omitempty"`
	TypeID    string `json:"typeId"`
	Priority  string `json:"priority"`
	// Assignee is the assignee's username, "" when unassigned.
	Assignee string `json:"assignee"`
	// AssigneeDeactivated: the assignee's account is deactivated.
	AssigneeDeactivated bool `json:"assigneeDeactivated,omitempty"`
	// Labels are the names of the issue's labels.
	Labels []string `json:"labels"`
	// DueDate is a calendar date, YYYY-MM-DD, "" when none.
	DueDate string `json:"dueDate"`
	// Claim says who is working on the issue, null when nobody claimed it.
	Claim *issues.Claim `json:"claim"`
	// Custom holds the custom attribute values by name; a user attribute's
	// value is the username.
	Custom          map[string]any `json:"custom"`
	Revision        int64          `json:"revision"`
	ContentRevision int64          `json:"contentRevision"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
	Warnings        []string       `json:"warnings,omitempty"`
}

// newIssueEntry renders an issue, naming its status, type and labels from
// the project's lists.
func newIssueEntry(i issues.Issue, statuses []issues.Status, types []issues.IssueType, labels []issues.Label) issueEntry {
	e := issueEntry{Key: i.Key, IssueID: i.ID, ProjectID: i.ProjectID, Title: i.Title, StatusID: i.StatusID, TypeID: i.TypeID,
		Priority: i.Priority, Assignee: i.AssigneeName, AssigneeDeactivated: i.AssigneeDeactivated, Labels: []string{}, DueDate: i.DueDate, Claim: i.Claim, Custom: i.Custom,
		Revision: i.Revision, ContentRevision: i.ContentRevision, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt}
	if e.Custom == nil {
		e.Custom = map[string]any{}
	}
	for _, id := range i.LabelIDs {
		if k := slices.IndexFunc(labels, func(l issues.Label) bool { return l.ID == id }); k >= 0 {
			e.Labels = append(e.Labels, labels[k].Name)
		}
	}
	if k := slices.IndexFunc(statuses, func(s issues.Status) bool { return s.ID == i.StatusID }); k >= 0 {
		e.Status = statuses[k].Name
	}
	if k := slices.IndexFunc(types, func(t issues.IssueType) bool { return t.ID == i.TypeID }); k >= 0 {
		e.Type = types[k].Name
	}
	return e
}

type keyArgs struct {
	OrgID string `json:"orgId"`
	Key   string `json:"key"`
}

var titleParam = required(text("title", "issue title, at most "+strconv.Itoa(issues.MaxTitleLen)+" characters"))

// issueByKey reads the issue a write names.
func (a *adapter) issueByKey(ctx context.Context, c call, orgID, key string) (issues.IssueView, error) {
	v, ok, err := a.issues.IssueByKey(ctx, c.token.Actor(c.client, c.agent), orgID, key)
	if err == nil && !ok {
		err = shared.NotFound(issues.KindIssue)
	}
	return v, err
}

// issueCommand dispatches a command on the issue with the key and renders the
// issue's new row.
func (a *adapter) issueCommand(ctx context.Context, c call, name string, in keyArgs, payload map[string]any) (any, error) {
	v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	payload["orgId"], payload["issueId"] = in.OrgID, v.Issue.ID
	var res issues.IssueWritten
	if err := a.dispatch(ctx, c, name, payload, &res); err != nil {
		return nil, err
	}
	out := writtenIssueEntry(res.Issue, v)
	out.Warnings = res.Warnings
	return out, nil
}

// writtenIssueEntry renders a written issue, with the names of v, the read
// before the write. The write's result names no assignee: the issue's members
// (or, for one who left, the earlier read) do.
func writtenIssueEntry(i issues.Issue, v issues.IssueView) issueEntry {
	switch k := slices.IndexFunc(v.Members, func(m issues.Member) bool { return m.UserID == i.AssigneeID }); {
	case k >= 0:
		i.AssigneeName = v.Members[k].Username
	case i.AssigneeID == v.Issue.AssigneeID:
		i.AssigneeName, i.AssigneeDeactivated = v.Issue.AssigneeName, v.Issue.AssigneeDeactivated
	}
	out := newIssueEntry(i, v.Statuses, v.Types, v.Labels)
	nameCustom(&out, i, v.Attributes, slices.Concat(v.Members, v.DeactivatedMembers))
	return out
}
