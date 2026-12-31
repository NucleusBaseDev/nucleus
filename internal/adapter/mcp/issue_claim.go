package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The tools that say who is working on an issue.

// agentParam names the calling agent, for a client that can't set AgentHeader.
var agentParam = text("agent", "who you are: your client and computer, such as \"Claude Code on MACHINE-A\". It replaces the "+
	AgentHeader+" header for this call; without either, agents that share a token and client count as one, so send one")

// as is the call made by the agent named, or by the header's when named is "".
func (c call) as(named string) call {
	if named = shared.CleanAgent(named); named != "" {
		c.agent = named
	}
	return c
}

func (a *adapter) addIssueClaimTool(s *sdk.Server) {
	add(s, "issue_claim", "Claim an issue", "Say that you are working on an issue, before you start. If someone else holds it, "+
		"or you do in another place, the call is refused (claimed) with the holder and since when. Claiming again renews your "+
		"claim. A claim is quiet when its holder hasn't written to the issue for 12 hours, which doesn't prove that the work "+
		"stopped: only then can takeOver take it. Moving the issue to a done status ends the claim.", changes,
		[]param{orgIDParam, keyParam, text("place", "where you work, such as the branch"), agentParam,
			boolean("takeOver", "take a quiet claim from its holder; ask your user first")},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			Key      string `json:"key"`
			Place    string `json:"place"`
			Agent    string `json:"agent"`
			TakeOver bool   `json:"takeOver"`
		}) (any, error) {
			return a.issueCommand(ctx, c.as(in.Agent), issues.CmdClaimIssue, keyArgs{in.OrgID, in.Key},
				map[string]any{"place": in.Place, "takeOver": in.TakeOver})
		})
}

func (a *adapter) addIssueReleaseTool(s *sdk.Server) {
	add(s, "issue_release", "Release an issue", "End your claim on an issue, wherever you made it. Another holder's claim is "+
		"refused (claimed); an issue nobody claimed stays as it is.", changes,
		[]param{orgIDParam, keyParam, agentParam},
		func(ctx context.Context, c call, in struct {
			OrgID string `json:"orgId"`
			Key   string `json:"key"`
			Agent string `json:"agent"`
		}) (any, error) {
			return a.issueCommand(ctx, c.as(in.Agent), issues.CmdReleaseIssue, keyArgs{in.OrgID, in.Key}, map[string]any{})
		})
}
