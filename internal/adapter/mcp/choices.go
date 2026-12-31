package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The tools that say that the choices in a page's or an issue's choice lists
// are final.

// choicesDoneHelp is told to agents on the reads that return the mark.
const choicesDoneHelp = "choicesDone says who finished choosing in its :::choose-one and :::choose-any lists, null for nobody: " +
	"{by, userId, user, kind (user or agent), client, agent, at, current}. current is false when an option or a choice " +
	"changed after that: then the choices may not be final, so ask before you act on them."

const setChoicesHelp = " at the moment (done true), or take that mark away (done false). " +
	"Whoever reads it sees who marked it and when, and whether a choice changed since. One mark covers every " +
	":::choose-one and :::choose-any list there, and a new one takes the place of the last. Refused when there is no such list. " +
	"Mark only choices that you were asked to make: when a person is to choose, they mark it themselves."

var doneParam = required(boolean("done", "true to mark the choices as done, false to take the mark away"))

type pageChoices struct {
	pageEntry
	ChoicesDone *pipeline.ChoicesDone `json:"choicesDone"`
}

func (a *adapter) addKBSetChoicesDoneTool(s *sdk.Server) {
	add(s, "kb_set_choices_done", "Mark a page's choices as done", "Say that the choices on a page are final as they are"+setChoicesHelp, changes,
		[]param{orgIDParam, pageIDParam, doneParam, agentParam},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			PageID string `json:"pageId"`
			Done   bool   `json:"done"`
			Agent  string `json:"agent"`
		}) (any, error) {
			var res kb.PageChoices
			err := a.dispatch(ctx, c.as(in.Agent), kb.CmdSetChoicesDone, map[string]any{"orgId": in.OrgID, "pageId": in.PageID, "done": in.Done}, &res)
			if err != nil {
				return nil, err
			}
			return pageChoices{newPageEntry(res.PageMeta, res.EffectiveTag), res.ChoicesDone}, nil
		})
}

type issueChoices struct {
	issueEntry
	ChoicesDone *pipeline.ChoicesDone `json:"choicesDone"`
}

func (a *adapter) addIssueSetChoicesDoneTool(s *sdk.Server) {
	add(s, "issue_set_choices_done", "Mark an issue's choices as done", "Say that the choices in an issue's description are final as they are"+setChoicesHelp, changes,
		[]param{orgIDParam, keyParam, doneParam, agentParam},
		func(ctx context.Context, c call, in struct {
			OrgID string `json:"orgId"`
			Key   string `json:"key"`
			Done  bool   `json:"done"`
			Agent string `json:"agent"`
		}) (any, error) {
			c = c.as(in.Agent)
			v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
			if err != nil {
				return nil, err
			}
			var res issues.IssueChoices
			if err := a.dispatch(ctx, c, issues.CmdSetChoicesDone, map[string]any{"orgId": in.OrgID, "issueId": v.Issue.ID, "done": in.Done}, &res); err != nil {
				return nil, err
			}
			return issueChoices{writtenIssueEntry(res.Issue, v), res.ChoicesDone}, nil
		})
}
