package links

import (
	"context"
	"encoding/json"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func init() {
	// AD-4: linking issues and pages is an Editor action.
	pipeline.Register(CmdLinkIssuePage, access.RoleEditor, linkIssuePage)
	pipeline.Register(CmdUnlinkIssuePage, access.RoleEditor, unlinkIssuePage)
}

// pairCmd is what both explicit-link commands share: the org file, the
// issue authorized against, both ends listed in Affects once the handler
// changed a row (AD-29), no version and no audit row.
type pairCmd struct {
	OrgID   string `json:"orgId"`
	IssueID string `json:"issueId"`
	PageID  string `json:"pageId"`

	changed bool
	inverse *pipeline.Inverse
}

func (c *pairCmd) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *pairCmd) Target() access.Target {
	return access.Target{Kind: KindIssue, ID: c.IssueID, OrgID: c.OrgID}
}

// MoreTargets: linking and unlinking change both ends, so the action needs
// Editor on the page as well as on the issue (FR-10). A malformed page id
// adds none, so the handler reports `validation`.
func (c *pairCmd) MoreTargets() []access.Target {
	if !isUUIDv7(c.PageID) {
		return nil
	}
	return []access.Target{{Kind: KindPage, ID: c.PageID, OrgID: c.OrgID}}
}
func (c *pairCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) {
	if !c.changed {
		return nil, nil
	}
	return []pipeline.ItemRef{{Kind: KindIssue, ID: c.IssueID}, {Kind: KindPage, ID: c.PageID}}, nil
}
func (c *pairCmd) MutatesItem() bool               { return true }
func (c *pairCmd) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (c *pairCmd) Inverse() *pipeline.Inverse      { return c.inverse }
func (c *pairCmd) Audit() string                   { return "" }

func invalid(reason, format string, args ...any) error {
	return pipeline.Errorf(pipeline.CodeValidation, format, args...).WithDetails(map[string]any{"reason": reason})
}

// isUUIDv7 is the one lowercase-UUIDv7 check (block ids use the same form).
func isUUIDv7(s string) bool { return doc.IsBlockID(s) }

func checkID(field, s string) error {
	if !isUUIDv7(s) {
		return invalid(field, "%s must be a lowercase UUIDv7", field)
	}
	return nil
}

// ends checks both ids and that both items are readable and live (or, with
// live false, only that their rows exist: unlinking, and undoing a link,
// works once an end is hidden): anything else is `not_found`, as for reads
// (AD-4).
func (c *pairCmd) ends(ctx context.Context, p Port, a access.Actor, live bool) error {
	if err := checkID("issueId", c.IssueID); err != nil {
		return err
	}
	if err := checkID("pageId", c.PageID); err != nil {
		return err
	}
	for _, it := range []struct{ kind, id string }{{KindIssue, c.IssueID}, {KindPage, c.PageID}} {
		check := p.ItemLive
		if !live {
			check = p.ItemExists
		}
		ok, err := check(ctx, it.kind, it.id)
		if err != nil {
			return err
		}
		if !ok || !access.CanRead(a, access.Target{Kind: it.kind, ID: it.id, OrgID: c.OrgID}) {
			return pipeline.Errorf(pipeline.CodeNotFound, "%s not found", it.kind)
		}
	}
	return nil
}

func payload(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// ---- links.LinkIssuePage ----------------------------------------------------

// LinkIssuePage links an issue to a page explicitly. Linking a pair that is
// already linked returns that link and changes nothing (idempotent); a
// LinkID naming another link is `conflict` id_taken.
type LinkIssuePage struct {
	pairCmd
	LinkID string `json:"linkId"`
}

func (c *LinkIssuePage) Action() string { return CmdLinkIssuePage }

func linkIssuePage(ctx context.Context, tx pipeline.Tx, a access.Actor, c *LinkIssuePage) (any, error) {
	if err := checkID("linkId", c.LinkID); err != nil {
		return nil, err
	}
	p := port(tx)
	if err := c.ends(ctx, p, a, true); err != nil {
		return nil, err
	}
	if l, ok, err := p.Explicit(ctx, c.IssueID, c.PageID); err != nil || ok {
		return l, err
	}
	if _, used, err := p.LinkByID(ctx, c.LinkID); err != nil {
		return nil, err
	} else if used {
		return nil, pipeline.Errorf(pipeline.CodeConflict, "the link id names another link").
			WithDetails(map[string]any{"reason": "id_taken"})
	}
	l := Link{
		ID: c.LinkID, Origin: OriginExplicit,
		SourceKind: KindIssue, SourceID: c.IssueID,
		TargetKind: KindPage, TargetID: c.PageID,
		CreatedBy: a.UserID, CreatedAt: now(),
	}
	if err := p.InsertLink(ctx, l); err != nil {
		return nil, err
	}
	c.changed = true
	c.inverse = &pipeline.Inverse{Name: CmdUnlinkIssuePage, Payload: payload(map[string]string{
		"orgId": c.OrgID, "issueId": c.IssueID, "pageId": c.PageID,
	})}
	return l, nil
}

// ---- links.UnlinkIssuePage --------------------------------------------------

// UnlinkIssuePage removes an issue's explicit link to a page. Content links
// between them stay (they are edited in the description). Unlinking a pair
// with no explicit link succeeds and changes nothing.
type UnlinkIssuePage struct {
	pairCmd
}

func (c *UnlinkIssuePage) Action() string { return CmdUnlinkIssuePage }

// UnlinkResult is links.UnlinkIssuePage's result.
type UnlinkResult struct {
	Removed bool `json:"removed"`
}

func unlinkIssuePage(ctx context.Context, tx pipeline.Tx, a access.Actor, c *UnlinkIssuePage) (any, error) {
	p := port(tx)
	if err := c.ends(ctx, p, a, false); err != nil {
		return nil, err
	}
	l, ok, err := p.DeleteExplicit(ctx, c.IssueID, c.PageID)
	if err != nil || !ok {
		return UnlinkResult{}, err
	}
	c.changed = true
	c.inverse = &pipeline.Inverse{Name: CmdLinkIssuePage, Payload: payload(map[string]string{
		"orgId": c.OrgID, "issueId": c.IssueID, "pageId": c.PageID, "linkId": l.ID,
	})}
	return UnlinkResult{Removed: true}, nil
}
