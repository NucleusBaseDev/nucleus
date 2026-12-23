package links

import (
	"context"
	"slices"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Typed issue→issue links (FR-43, AD-29): stored once in canonical
// direction, the inverse words computed on read (Seen). Both commands
// change both issues, so they need Editor on both and list both in Affects.

func init() {
	pipeline.Register(CmdLinkIssues, access.RoleEditor, linkIssues)
	pipeline.Register(CmdUnlinkIssues, access.RoleEditor, unlinkIssues)
}

// typedCmd is what both typed-link commands share: the org file, both
// issues in Affects once a row changed, no version and no audit row.
type typedCmd struct {
	OrgID string `json:"orgId"`

	ends    [2]string
	changed bool
	inverse *pipeline.Inverse
}

func (c *typedCmd) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *typedCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) {
	if !c.changed {
		return nil, nil
	}
	return []pipeline.ItemRef{{Kind: KindIssue, ID: c.ends[0]}, {Kind: KindIssue, ID: c.ends[1]}}, nil
}
func (c *typedCmd) MutatesItem() bool               { return true }
func (c *typedCmd) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (c *typedCmd) Inverse() *pipeline.Inverse      { return c.inverse }
func (c *typedCmd) Audit() string                   { return "" }

func issueTarget(orgID, id string) access.Target {
	return access.Target{Kind: KindIssue, ID: id, OrgID: orgID}
}

// checkType is a valid link type, compared ignoring case and spaces.
func checkType(t string) (string, error) {
	t = strings.ToLower(strings.TrimSpace(t))
	if slices.Contains(LinkTypes, t) {
		return t, nil
	}
	return "", pipeline.Errorf(pipeline.CodeValidation, "type %q is not one of %s", t, strings.Join(LinkTypes, ", ")).
		WithDetails(map[string]any{"reason": "type", "valid": LinkTypes})
}

// canonical is the stored direction of a typed link from one issue to
// another: relates goes from the lower id to the higher.
func canonical(linkType, from, to string) (source, target string) {
	if linkType == TypeRelates && to < from {
		return to, from
	}
	return from, to
}

// readableIssue checks that the issue's row exists (live, unless live is
// false) and the actor can read it: anything else is `not_found` (AD-4).
func readableIssue(ctx context.Context, p Port, a access.Actor, orgID, id string, live bool) error {
	check := p.ItemLive
	if !live {
		check = p.ItemExists
	}
	ok, err := check(ctx, KindIssue, id)
	if err != nil {
		return err
	}
	if !ok || !access.CanRead(a, issueTarget(orgID, id)) {
		return pipeline.Errorf(pipeline.CodeNotFound, "issue not found")
	}
	return nil
}

// ---- links.LinkIssues -------------------------------------------------------

// LinkIssues links one issue to another with a type: "A blocks B", "A
// duplicates B" or "A relates to B". A self link is `validation` self; a
// second link of the type between the two issues (either direction for
// relates) is `conflict` link_taken. Repeating the command with the same
// link id returns the link.
type LinkIssues struct {
	typedCmd
	LinkID      string `json:"linkId"`
	FromIssueID string `json:"fromIssueId"`
	ToIssueID   string `json:"toIssueId"`
	Type        string `json:"type"`
}

func (c *LinkIssues) Action() string        { return CmdLinkIssues }
func (c *LinkIssues) Target() access.Target { return issueTarget(c.OrgID, c.FromIssueID) }

// MoreTargets: the link changes both issues, so it needs Editor on the
// other one too. A malformed id adds none, so the handler reports it.
func (c *LinkIssues) MoreTargets() []access.Target {
	if !shared.IsUUIDv7(c.ToIssueID) || c.ToIssueID == c.FromIssueID {
		return nil
	}
	return []access.Target{issueTarget(c.OrgID, c.ToIssueID)}
}

func linkIssues(ctx context.Context, tx pipeline.Tx, a access.Actor, c *LinkIssues) (any, error) {
	for _, f := range []struct{ name, v string }{{"linkId", c.LinkID}, {"fromIssueId", c.FromIssueID}, {"toIssueId", c.ToIssueID}} {
		if err := shared.CheckID(f.name, f.v); err != nil {
			return nil, err
		}
	}
	t, err := checkType(c.Type)
	if err != nil {
		return nil, err
	}
	if c.FromIssueID == c.ToIssueID {
		return nil, shared.Invalid("self", "an issue cannot be linked to itself")
	}
	p := port(tx)
	for _, id := range []string{c.FromIssueID, c.ToIssueID} {
		if err := readableIssue(ctx, p, a, c.OrgID, id, true); err != nil {
			return nil, err
		}
	}
	source, target := canonical(t, c.FromIssueID, c.ToIssueID)
	if l, ok, err := p.TypedLink(ctx, source, target, t); err != nil {
		return nil, err
	} else if ok {
		if l.ID == c.LinkID {
			return l, nil
		}
		return nil, pipeline.Errorf(pipeline.CodeConflict, "the issues are already linked so").
			WithDetails(map[string]any{"reason": "link_taken", "linkId": l.ID})
	}
	if _, used, err := p.LinkByID(ctx, c.LinkID); err != nil {
		return nil, err
	} else if used {
		return nil, pipeline.Errorf(pipeline.CodeConflict, "the link id names another link").
			WithDetails(map[string]any{"reason": "id_taken"})
	}
	l := Link{
		ID: c.LinkID, Origin: OriginExplicit,
		SourceKind: KindIssue, SourceID: source,
		TargetKind: KindIssue, TargetID: target,
		LinkType: t, CreatedBy: a.UserID, CreatedAt: now(),
	}
	if err := p.InsertLink(ctx, l); err != nil {
		return nil, err
	}
	c.ends, c.changed = [2]string{source, target}, true
	c.inverse = &pipeline.Inverse{Name: CmdUnlinkIssues, Payload: payload(map[string]string{
		"orgId": c.OrgID, "issueId": c.FromIssueID, "linkId": l.ID,
	})}
	return l, nil
}

// ---- links.UnlinkIssues -----------------------------------------------------

// UnlinkIssues removes a typed link of the issue: named by LinkID, or by
// OtherIssueID and Type as "IssueID Type OtherIssueID" (for relates, either
// order). It needs Editor on both issues. Removing a link that does not
// exist succeeds and changes nothing; a link id naming a link the issue is
// not an end of is `not_found`.
type UnlinkIssues struct {
	typedCmd
	IssueID      string `json:"issueId"`
	LinkID       string `json:"linkId,omitempty"`
	OtherIssueID string `json:"otherIssueId,omitempty"`
	Type         string `json:"type,omitempty"`
}

func (c *UnlinkIssues) Action() string        { return CmdUnlinkIssues }
func (c *UnlinkIssues) Target() access.Target { return issueTarget(c.OrgID, c.IssueID) }

func unlinkIssues(ctx context.Context, tx pipeline.Tx, a access.Actor, c *UnlinkIssues) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	p := port(tx)
	var (
		l   Link
		ok  bool
		err error
	)
	if c.LinkID != "" {
		if c.OtherIssueID != "" || c.Type != "" {
			return nil, shared.Invalid("link", "give linkId, or otherIssueId and type, not both")
		}
		if err := shared.CheckID("linkId", c.LinkID); err != nil {
			return nil, err
		}
		if l, ok, err = p.LinkByID(ctx, c.LinkID); err != nil {
			return nil, err
		}
		if ok && (l.LinkType == "" || (l.SourceID != c.IssueID && l.TargetID != c.IssueID)) {
			return nil, pipeline.Errorf(pipeline.CodeNotFound, "link not found")
		}
	} else {
		if err := shared.CheckID("otherIssueId", c.OtherIssueID); err != nil {
			return nil, err
		}
		t, err := checkType(c.Type)
		if err != nil {
			return nil, err
		}
		source, target := canonical(t, c.IssueID, c.OtherIssueID)
		if l, ok, err = p.TypedLink(ctx, source, target, t); err != nil {
			return nil, err
		}
	}
	if err := readableIssue(ctx, p, a, c.OrgID, c.IssueID, false); err != nil {
		return nil, err
	}
	if !ok {
		return UnlinkResult{}, nil
	}
	other := l.TargetID
	if other == c.IssueID {
		other = l.SourceID
	}
	// The other end changes too: Editor on it as well (FR-10).
	if err := readableIssue(ctx, p, a, c.OrgID, other, false); err != nil {
		return nil, err
	}
	if !access.Can(a, access.Action{Name: CmdUnlinkIssues, MinRole: access.RoleEditor}, issueTarget(c.OrgID, other)) {
		return nil, pipeline.Errorf(pipeline.CodeForbidden, "%s not allowed on issue", CmdUnlinkIssues)
	}
	if err := p.DeleteLinks(ctx, []string{l.ID}); err != nil {
		return nil, err
	}
	c.ends, c.changed = [2]string{l.SourceID, l.TargetID}, true
	c.inverse = &pipeline.Inverse{Name: CmdLinkIssues, Payload: payload(map[string]string{
		"orgId": c.OrgID, "linkId": l.ID, "fromIssueId": l.SourceID, "toIssueId": l.TargetID, "type": l.LinkType,
	})}
	return UnlinkResult{Removed: true}, nil
}
