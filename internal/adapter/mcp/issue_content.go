package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The tools on an issue's description: whole, by section, and its criteria.

var issueSectionParam = required(text("section", "the heading's block id, its text, or a path such as \"Goal > Scope\""))

type issueSectionRead struct {
	Key             string     `json:"key"`
	IssueID         string     `json:"issueId"`
	ContentRevision int64      `json:"contentRevision"`
	Section         kb.Section `json:"section"`
	Markdown        string     `json:"markdown"`
}

func (a *adapter) readIssueSection(ctx context.Context, c call, in struct {
	OrgID   string `json:"orgId"`
	Key     string `json:"key"`
	Section string `json:"section"`
}) (any, error) {
	s, ok, err := a.issues.DescriptionSection(ctx, c.token.Actor(c.client, c.agent), in.OrgID, in.Key, in.Section)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindIssue)
	}
	return issueSectionRead{Key: s.Key, IssueID: s.IssueID, ContentRevision: s.ContentRevision, Section: s.Section,
		Markdown: s.Markdown}, nil
}

func (a *adapter) addIssueUpdateDescriptionTool(s *sdk.Server) {
	add(s, "issue_update_description", "Update an issue's description", "Replace an issue's whole description with Markdown. "+
		"Read the issue first and send its contentRevision: if it changed since, the answer is stale_revision with the "+
		"latest contentRevision and markdown. "+markdownHelp, changes,
		[]param{orgIDParam, keyParam, required(text("description", "the whole new description, as Markdown")),
			baseRevisionParam},
		func(ctx context.Context, c call, in struct {
			OrgID               string `json:"orgId"`
			Key                 string `json:"key"`
			Description         string `json:"description"`
			BaseContentRevision int64  `json:"baseContentRevision"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdUpdateDescription, keyArgs{in.OrgID, in.Key},
				map[string]any{"markdown": in.Description, "baseContentRevision": in.BaseContentRevision})
		})
}

func (a *adapter) addIssueReadSectionTool(s *sdk.Server) {
	add(s, "issue_read_section", "Read a section of an issue", "Read one section of an issue's description (a heading "+
		"and everything under it) as Markdown, with the issue's contentRevision.", reads, []param{orgIDParam, keyParam, issueSectionParam},
		a.readIssueSection)
}

func (a *adapter) addIssueUpdateSectionTool(s *sdk.Server) {
	add(s, "issue_update_section", "Update a section of an issue", "Replace one section of an issue's description (a "+
		"heading and everything under it) with Markdown, without resending the rest; every block outside the section is "+
		"kept exactly. The Markdown must start with the section's heading; empty Markdown deletes the section. A missing "+
		"section is added in the standard order (Problem, Goal, Steps to reproduce, Expected behaviour, Acceptance "+
		"criteria, Out of scope, Agent notes, Outcome), else at the end. Send the issue's contentRevision: if it changed "+
		"since, the answer is stale_revision with the latest contentRevision, the section and its markdown. "+markdownHelp,
		changes, []param{orgIDParam, keyParam, issueSectionParam,
			required(text("markdown", "the section's new Markdown, starting with its heading; empty to delete it")),
			baseRevisionParam},
		func(ctx context.Context, c call, in struct {
			OrgID               string `json:"orgId"`
			Key                 string `json:"key"`
			Section             string `json:"section"`
			Markdown            string `json:"markdown"`
			BaseContentRevision int64  `json:"baseContentRevision"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdUpdateDescriptionSection, keyArgs{in.OrgID, in.Key},
				map[string]any{"section": in.Section, "markdown": in.Markdown, "baseContentRevision": in.BaseContentRevision})
		})
}

func (a *adapter) addIssueCheckCriterionTool(s *sdk.Server) {
	criterion := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"n":    map[string]any{"type": "integer", "minimum": 1, "description": "the item's number among the section's task items, from 1"},
		"text": map[string]any{"type": "string", "description": "the item's text (case and extra spaces ignored)"},
	}}
	add(s, "issue_check_criterion", "Tick criteria", "Tick (or, with checked false, untick) task items of an issue's "+
		"description, such as acceptance criteria, without resending it. Name each item by its number among the task "+
		"items of the section, in order, or by its text. The section is \"Acceptance criteria\" by default, or the whole "+
		"description when there is none. No contentRevision is needed: the latest description is changed and the last "+
		"write wins. In a :::choose-one list a ticked item takes the place of the one ticked before, and two of its items in one "+
		"call are refused. Items already so change nothing; an unknown item is refused with the section's items.", changes,
		[]param{orgIDParam, keyParam,
			required(param{name: "items", schema: map[string]any{"type": "array", "minItems": 1, "maxItems": issues.MaxCriteria,
				"items": criterion, "description": "the items to set"}}),
			required(boolean("checked", "true to tick, false to untick")),
			text("section", "the section holding the items: a heading's block id, text or path")},
		func(ctx context.Context, c call, in struct {
			OrgID string `json:"orgId"`
			Key   string `json:"key"`
			Items []struct {
				N    int    `json:"n"`
				Text string `json:"text"`
			} `json:"items"`
			Checked bool   `json:"checked"`
			Section string `json:"section"`
		}) (any, error) {
			items := make([]map[string]any, len(in.Items))
			for k, it := range in.Items {
				items[k] = map[string]any{"n": it.N, "text": it.Text}
			}
			return a.issueCommand(ctx, c, issues.CmdCheckCriteria, keyArgs{in.OrgID, in.Key},
				map[string]any{"items": items, "checked": in.Checked, "section": in.Section})
		})
}
