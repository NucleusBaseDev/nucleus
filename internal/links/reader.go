package links

import (
	"context"
	"sort"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Reader is the links module's query interface for adapters. Every read is
// authorized with access (AD-4): the item asked about must be readable
// (else not found), and every linked item listed must be readable and live
// (others are left out, never named).
type Reader struct {
	store Store
}

// NewReader returns a Reader over s.
func NewReader(s Store) *Reader { return &Reader{store: s} }

func readable(a access.Actor, orgID, kind, id string) bool {
	return access.CanRead(a, access.Target{Kind: kind, ID: id, OrgID: orgID})
}

// IssueBacklink is an issue linking to a page: from its description
// (origin content) or by an explicit link (origin explicit, which wins when
// both exist). LinkedAt is the earliest of its links.
type IssueBacklink struct {
	IssueSummary
	LinkedAt time.Time `json:"linkedAt"`
	Origin   string    `json:"origin"`
}

// PageBacklink is a page whose content links to the item.
type PageBacklink struct {
	PageSummary
	LinkedAt time.Time `json:"linkedAt"`
}

// LinkOut is one target a page's content links to; TargetBlockID is the
// heading of a section link.
type LinkOut struct {
	Kind          string        `json:"kind"`
	Page          *PageSummary  `json:"page,omitempty"`
	Issue         *IssueSummary `json:"issue,omitempty"`
	TargetBlockID string        `json:"targetBlockId,omitempty"`
	LinkedAt      time.Time     `json:"linkedAt"`
}

// Backlinks is a page's Backlinks panel: the issues and pages linking to
// it, and its own outgoing links. Each list is newest first. Truncated says
// a list stopped at MaxLinks.
type Backlinks struct {
	PageID    string          `json:"pageId"`
	Issues    []IssueBacklink `json:"issues"`
	Pages     []PageBacklink  `json:"pages"`
	LinksOut  []LinkOut       `json:"linksOut"`
	Truncated bool            `json:"truncated,omitempty"`
}

// LinkedPage is a page on an issue's Linked pages: Content and Explicit say
// which kinds of link join them; LinkID is the explicit link's id.
type LinkedPage struct {
	PageSummary
	LinkedAt time.Time `json:"linkedAt"`
	Content  bool      `json:"content"`
	Explicit bool      `json:"explicit"`
	LinkID   string    `json:"linkId,omitempty"`
}

// IssueLinks is an issue's Linked pages: the pages it links to (its
// description and its explicit links) and the pages whose content links to
// it. Each list is newest first. Truncated says a list stopped at MaxLinks.
type IssueLinks struct {
	IssueID  string       `json:"issueId"`
	Outgoing []LinkedPage `json:"outgoing"`
	Incoming []LinkedPage `json:"incoming"`
	// Typed are the issue's typed links to other issues, oldest first.
	Typed     []TypedLink `json:"typed"`
	Truncated bool        `json:"truncated,omitempty"`
	// TypedTruncated says Typed stopped at MaxLinks.
	TypedTruncated bool `json:"typedTruncated,omitempty"`
}

// TypedLink is a typed issue link as one of its ends sees it (FR-43): Type
// reads from this issue ("blocks", "is blocked by", "duplicates", "is
// duplicated by", "relates to"); LinkType is the stored type and Outgoing
// says this issue is the stored source.
type TypedLink struct {
	LinkID   string       `json:"linkId"`
	Type     string       `json:"type"`
	LinkType string       `json:"linkType"`
	Outgoing bool         `json:"outgoing"`
	Issue    IssueSummary `json:"issue"`
	LinkedAt time.Time    `json:"linkedAt"`
}

// IssuePageBatch reads one stable keyset of a single direction. The returned
// checkpoint is the last scanned group, including groups hidden by access.
func (r *Reader) IssuePageBatch(ctx context.Context, a access.Actor, orgID, issueID string, incoming bool, before time.Time, beforeID string, limit int, legacy bool) (pages []LinkedPage, checkpoint *Grouped, fingerprint string, more, ok bool, err error) {
	if ok, err = r.live(ctx, a, orgID, KindIssue, issueID); err != nil || !ok {
		return
	}
	var gs []Grouped
	read := r.store.IndexedIssuePageGroups
	if legacy {
		read = r.store.IssuePageGroups
	}
	gs, fingerprint, err = read(ctx, orgID, issueID, incoming, before, beforeID, limit+1)
	if err != nil {
		return
	}
	if len(gs) > limit {
		more = true
		gs = gs[:limit]
	}
	if len(gs) == 0 {
		return []LinkedPage{}, nil, fingerprint, false, true, nil
	}
	checkpoint = &gs[len(gs)-1]
	var ps map[string]PageSummary
	ps, _, err = r.summaries(ctx, a, orgID, gs)
	if err != nil {
		return
	}
	pages = []LinkedPage{}
	for _, g := range gs {
		if p, visible := ps[g.ID]; visible {
			pages = append(pages, LinkedPage{PageSummary: p, LinkedAt: g.LinkedAt, Content: g.Content, Explicit: g.Explicit, LinkID: g.LinkID})
		}
	}
	return
}

// IssueTitle is an issue of the title index.
type IssueTitle struct {
	ID             string `json:"id"`
	Key            string `json:"key"`
	Title          string `json:"title"`
	StatusCategory string `json:"statusCategory"`
	StatusName     string `json:"statusName"`
	ProjectID      string `json:"projectId"`
}

// Titles is the client title index (AD-24): every accessible page, issue
// and project of the org, for pickers and chips.
type Titles struct {
	Pages    []PageSummary    `json:"pages"`
	Issues   []IssueTitle     `json:"issues"`
	Projects []ProjectSummary `json:"projects"`
}

// summaries reads the live, readable pages and issues among the groups.
func (r *Reader) summaries(ctx context.Context, a access.Actor, orgID string, gs []Grouped) (map[string]PageSummary, map[string]IssueSummary, error) {
	var pageIDs, issueIDs []string
	for _, g := range gs {
		if g.Kind == KindPage {
			pageIDs = append(pageIDs, g.ID)
		} else if g.Kind == KindIssue {
			issueIDs = append(issueIDs, g.ID)
		}
	}
	pages := map[string]PageSummary{}
	issues := map[string]IssueSummary{}
	if len(pageIDs) > 0 {
		ps, err := r.store.Pages(ctx, orgID, pageIDs)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range ps {
			if readable(a, orgID, KindPage, p.ID) {
				pages[p.ID] = p
			}
		}
	}
	if len(issueIDs) > 0 {
		is, err := r.store.Issues(ctx, orgID, issueIDs)
		if err != nil {
			return nil, nil, err
		}
		for _, i := range is {
			if readable(a, orgID, KindIssue, i.ID) {
				issues[i.ID] = i
			}
		}
	}
	return pages, issues, nil
}

// groups reads one direction's groups, one past the cap to tell a cut.
func (r *Reader) groups(ctx context.Context, orgID, kind, id string, incoming bool) ([]Grouped, bool, error) {
	read := r.store.Outgoing
	if incoming {
		read = r.store.Incoming
	}
	gs, err := read(ctx, orgID, kind, id, MaxLinks+1)
	if err != nil || len(gs) <= MaxLinks {
		return gs, false, err
	}
	return gs[:MaxLinks], true, nil
}

// live reports whether kind/id is a live item the actor can read.
func (r *Reader) live(ctx context.Context, a access.Actor, orgID, kind, id string) (bool, error) {
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(id) || !readable(a, orgID, kind, id) {
		return false, nil
	}
	var n int
	if kind == KindPage {
		ps, err := r.store.Pages(ctx, orgID, []string{id})
		if err != nil {
			return false, err
		}
		n = len(ps)
	} else {
		is, err := r.store.Issues(ctx, orgID, []string{id})
		if err != nil {
			return false, err
		}
		n = len(is)
	}
	return n > 0, nil
}

// Backlinks returns a page's backlinks and links out; false when the page
// is not readable.
func (r *Reader) Backlinks(ctx context.Context, a access.Actor, orgID, pageID string) (Backlinks, bool, error) {
	if ok, err := r.live(ctx, a, orgID, KindPage, pageID); err != nil || !ok {
		return Backlinks{}, false, err
	}
	out := Backlinks{PageID: pageID, Issues: []IssueBacklink{}, Pages: []PageBacklink{}, LinksOut: []LinkOut{}}
	in, cut, err := r.groups(ctx, orgID, KindPage, pageID, true)
	if err != nil {
		return Backlinks{}, false, err
	}
	out.Truncated = cut
	pages, issues, err := r.summaries(ctx, a, orgID, in)
	if err != nil {
		return Backlinks{}, false, err
	}
	for _, g := range in {
		if s, ok := issues[g.ID]; ok && g.Kind == KindIssue {
			origin := OriginContent
			if g.Explicit {
				origin = OriginExplicit
			}
			out.Issues = append(out.Issues, IssueBacklink{IssueSummary: s, LinkedAt: g.LinkedAt, Origin: origin})
		} else if s, ok := pages[g.ID]; ok && g.Kind == KindPage {
			out.Pages = append(out.Pages, PageBacklink{PageSummary: s, LinkedAt: g.LinkedAt})
		}
	}

	outgoing, cut, err := r.groups(ctx, orgID, KindPage, pageID, false)
	if err != nil {
		return Backlinks{}, false, err
	}
	out.Truncated = out.Truncated || cut
	if pages, issues, err = r.summaries(ctx, a, orgID, outgoing); err != nil {
		return Backlinks{}, false, err
	}
	for _, g := range outgoing {
		o := LinkOut{Kind: g.Kind, TargetBlockID: g.BlockID, LinkedAt: g.LinkedAt}
		if s, ok := pages[g.ID]; ok && g.Kind == KindPage {
			o.Page = &s
		} else if s, ok := issues[g.ID]; ok && g.Kind == KindIssue {
			o.Issue = &s
		} else {
			continue
		}
		out.LinksOut = append(out.LinksOut, o)
	}
	return out, true, nil
}

// IssueLinks returns the pages an issue links to and the pages linking to
// it; false when the issue is not readable.
func (r *Reader) IssueLinks(ctx context.Context, a access.Actor, orgID, issueID string) (IssueLinks, bool, error) {
	if ok, err := r.live(ctx, a, orgID, KindIssue, issueID); err != nil || !ok {
		return IssueLinks{}, false, err
	}
	out := IssueLinks{IssueID: issueID}
	collect := func(incoming bool) ([]LinkedPage, error) {
		gs, cut, err := r.groups(ctx, orgID, KindIssue, issueID, incoming)
		if err != nil {
			return nil, err
		}
		out.Truncated = out.Truncated || cut
		pages, _, err := r.summaries(ctx, a, orgID, gs)
		if err != nil {
			return nil, err
		}
		// Section links of one page arrive as separate groups: one chip per page.
		by := map[string]*LinkedPage{}
		res := []LinkedPage{}
		var order []string
		for _, g := range gs {
			s, ok := pages[g.ID]
			if g.Kind != KindPage || !ok {
				continue
			}
			lp := by[g.ID]
			if lp == nil {
				lp = &LinkedPage{PageSummary: s, LinkedAt: g.LinkedAt}
				by[g.ID] = lp
				order = append(order, g.ID)
			}
			lp.Content = lp.Content || g.Content
			if g.Explicit {
				lp.Explicit, lp.LinkID = true, g.LinkID
			}
			if g.LinkedAt.Before(lp.LinkedAt) {
				lp.LinkedAt = g.LinkedAt
			}
		}
		for _, id := range order {
			res = append(res, *by[id])
		}
		sort.SliceStable(res, func(i, j int) bool { return res[i].LinkedAt.After(res[j].LinkedAt) })
		return res, nil
	}
	var err error
	if out.Outgoing, err = collect(false); err != nil {
		return IssueLinks{}, false, err
	}
	if out.Incoming, err = collect(true); err != nil {
		return IssueLinks{}, false, err
	}
	if out.Typed, err = r.typed(ctx, a, orgID, issueID, &out.TypedTruncated); err != nil {
		return IssueLinks{}, false, err
	}
	return out, true, nil
}

// typed reads the issue's typed links whose other end is live and readable.
func (r *Reader) typed(ctx context.Context, a access.Actor, orgID, issueID string, cut *bool) ([]TypedLink, error) {
	ls, err := r.store.TypedLinks(ctx, orgID, issueID, MaxLinks+1)
	if err != nil {
		return nil, err
	}
	if len(ls) > MaxLinks {
		ls, *cut = ls[:MaxLinks], true
	}
	gs := make([]Grouped, 0, len(ls))
	for _, l := range ls {
		other := l.TargetID
		if other == issueID {
			other = l.SourceID
		}
		gs = append(gs, Grouped{Kind: KindIssue, ID: other})
	}
	_, issues, err := r.summaries(ctx, a, orgID, gs)
	if err != nil {
		return nil, err
	}
	out := []TypedLink{}
	for k, l := range ls {
		s, ok := issues[gs[k].ID]
		if !ok {
			continue
		}
		from := l.SourceID == issueID
		out = append(out, TypedLink{LinkID: l.ID, Type: Seen(l.LinkType, from), LinkType: l.LinkType, Outgoing: from,
			Issue: s, LinkedAt: l.CreatedAt})
	}
	return out, nil
}

// Titles returns the org's title index: every live page and issue the actor
// can read, and the projects they belong to. False when the org does not
// exist or is not readable.
func (r *Reader) Titles(ctx context.Context, a access.Actor, orgID string) (Titles, bool, error) {
	if !shared.IsUUIDv7(orgID) || !access.Visible(a, access.Target{Kind: "org", ID: orgID, OrgID: orgID}) {
		return Titles{}, false, nil
	}
	if ok, err := r.store.OrgExists(ctx, orgID); err != nil || !ok {
		return Titles{}, false, err
	}
	out := Titles{Pages: []PageSummary{}, Issues: []IssueTitle{}, Projects: []ProjectSummary{}}
	ps, err := r.store.Pages(ctx, orgID, nil)
	if err != nil {
		return Titles{}, false, err
	}
	// Grants stop at the KB and the project (FR-10): every page of a
	// workspace, and every issue of a project, shares one answer.
	wsRead := map[string]bool{}
	for _, p := range ps {
		ok, seen := wsRead[p.WorkspaceID]
		if !seen {
			var sure bool
			ok, sure = access.ReadDecided(a, access.Target{Kind: KindPage, ID: p.ID, OrgID: orgID})
			if sure {
				wsRead[p.WorkspaceID] = ok
			}
		}
		if ok {
			out.Pages = append(out.Pages, p)
		}
	}
	is, err := r.store.Issues(ctx, orgID, nil)
	if err != nil {
		return Titles{}, false, err
	}
	used := map[string]bool{}
	prRead := map[string]bool{}
	for _, i := range is {
		ok, seen := prRead[i.ProjectID]
		if !seen {
			var sure bool
			ok, sure = access.ReadDecided(a, access.Target{Kind: KindIssue, ID: i.ID, OrgID: orgID})
			if sure {
				prRead[i.ProjectID] = ok
			}
		}
		if ok {
			out.Issues = append(out.Issues, IssueTitle{
				ID: i.ID, Key: i.Key, Title: i.Title, ProjectID: i.ProjectID,
				StatusCategory: i.Status.Category, StatusName: i.Status.Name,
			})
			used[i.ProjectID] = true
		}
	}
	prs, err := r.store.Projects(ctx, orgID)
	if err != nil {
		return Titles{}, false, err
	}
	for _, p := range prs {
		if used[p.ID] || readable(a, orgID, "project", p.ID) {
			out.Projects = append(out.Projects, p)
		}
	}
	return out, true, nil
}
