package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/links"
)

// Typed links between issues.

type issuesLinkArgs struct {
	OrgID  string `json:"orgId"`
	Key    string `json:"key"`
	Type   string `json:"type"`
	To     string `json:"to"`
	LinkID string `json:"linkId"`
}

type issuesLink struct {
	LinkID  string `json:"linkId"`
	Key     string `json:"key"`
	Type    string `json:"type"`
	To      string `json:"to"`
	Removed *bool  `json:"removed,omitempty"`
}

func (a *adapter) linkIssues(ctx context.Context, c call, in issuesLinkArgs) (any, error) {
	from, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	to, err := a.issueByKey(ctx, c, in.OrgID, in.To)
	if err != nil {
		return nil, err
	}
	var res links.Link
	if err := a.dispatch(ctx, c, links.CmdLinkIssues, map[string]any{"orgId": in.OrgID, "linkId": entityID(""),
		"fromIssueId": from.Issue.ID, "toIssueId": to.Issue.ID, "type": in.Type}, &res); err != nil {
		return nil, err
	}
	return issuesLink{LinkID: res.ID, Key: from.Issue.Key, Type: res.LinkType, To: to.Issue.Key}, nil
}

func (a *adapter) unlinkIssues(ctx context.Context, c call, in issuesLinkArgs) (any, error) {
	if (in.LinkID == "") == (in.To == "" && in.Type == "") {
		return nil, badArguments("give linkId, or type and to")
	}
	from, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"orgId": in.OrgID, "issueId": from.Issue.ID}
	out := issuesLink{LinkID: in.LinkID, Key: from.Issue.Key, Type: in.Type, To: in.To}
	if in.LinkID != "" {
		payload["linkId"] = in.LinkID
		// Name the link being removed: how it reads from this issue, and the other issue.
		l, ok, err := a.links.IssueLinks(ctx, c.token.Actor(c.client, c.agent), in.OrgID, from.Issue.ID)
		if err != nil {
			return nil, err
		}
		for _, t := range l.Typed {
			if ok && t.LinkID == in.LinkID {
				out.Type, out.To = t.Type, t.Issue.Key
			}
		}
	} else {
		if in.To == "" || in.Type == "" {
			return nil, badArguments("give both type and to")
		}
		to, err := a.issueByKey(ctx, c, in.OrgID, in.To)
		if err != nil {
			return nil, err
		}
		payload["otherIssueId"], payload["type"] = to.Issue.ID, in.Type
		out.To = to.Issue.Key
	}
	var res links.UnlinkResult
	if err := a.dispatch(ctx, c, links.CmdUnlinkIssues, payload, &res); err != nil {
		return nil, err
	}
	out.Removed = &res.Removed
	return out, nil
}

func (a *adapter) addIssueLinkTool(s *sdk.Server) {
	linkType := enum("type", "blocks, duplicates or relates: key blocks to, key duplicates to, key relates to to", links.LinkTypes)
	add(s, "issue_link", "Link two issues", "Link an issue to another issue with a type: blocks, duplicates or relates. "+
		"The other issue shows the inverse (is blocked by, is duplicated by, relates to). A self link is refused (self), "+
		"and so is a second link of the same type between the two issues (link_taken; either direction for relates).", adds,
		[]param{orgIDParam, keyParam, required(linkType), required(text("to", "the other issue's key"))}, a.linkIssues)
}

func (a *adapter) addIssueUnlinkTool(s *sdk.Server) {
	add(s, "issue_unlink", "Unlink two issues", "Remove a typed link of an issue: by its linkId (from issue_get), or by "+
		"type and the other issue's key as key type to. Removing a link that does not exist changes nothing.", changes,
		[]param{orgIDParam, keyParam, text("linkId", "the link's id, from issue_get's links"),
			enum("type", "blocks, duplicates or relates, with to", links.LinkTypes), text("to", "the other issue's key, with type")},
		a.unlinkIssues)
}
