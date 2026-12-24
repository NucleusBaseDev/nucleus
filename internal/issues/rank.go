package issues

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The order people give a project's issues by hand: one order per project,
// shared by everyone, kept as a fractional-index rank on each issue (AD-12).
// Moving an issue writes that issue only. Trashed issues keep their rank, so
// a restored one comes back to its place.

// CmdReorder moves an issue within its project's order.
const CmdReorder = "issues.Reorder"

func init() {
	pipeline.Register(CmdReorder, access.RoleEditor, reorder)
}

// ---- ranks ------------------------------------------------------------------

// A rank is a whole number of fixed width, then an optional fraction in
// rankDigits that never ends in the lowest digit, so there is always a rank
// between two others. New issues take the next whole number at the top: ranks
// don't grow with the project, only with moves into the same gap.
const (
	rankDigits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	rankWhole  = 12
	// rankMiddle leaves as much room above the first issue as below it.
	// Migration 0022 and SpreadRanks count from it too.
	rankMiddle = 500_000_000_000
	// maxRankLen is reached after a few hundred moves into one gap; the
	// project's ranks are then spread again.
	maxRankLen = 64
)

func wholeRank(n int64) string { return fmt.Sprintf("%0*d", rankWhole, n) }

func validRank(r string) bool {
	if len(r) < rankWhole || strings.Trim(r[:rankWhole], "0123456789") != "" {
		return false
	}
	fraction := r[rankWhole:]
	return strings.Trim(fraction, rankDigits) == "" && !strings.HasSuffix(fraction, "0")
}

// rankBetween is a rank after lo and before hi; "" is no bound. It is false
// when there is none to give (equal or malformed ranks) or it would be too
// long: the ranks need spreading.
func rankBetween(lo, hi string) (string, bool) {
	if (lo != "" && !validRank(lo)) || (hi != "" && !validRank(hi)) || (lo != "" && hi != "" && lo >= hi) {
		return "", false
	}
	whole := func(r string) int64 {
		n, _ := strconv.ParseInt(r[:rankWhole], 10, 64) // validRank: all digits
		return n
	}
	var r string
	switch {
	case lo == "" && hi == "":
		r = wholeRank(rankMiddle)
	case lo == "":
		r = wholeRank(whole(hi) - 1)
	case hi == "" || whole(lo)+1 < whole(hi):
		r = wholeRank(whole(lo) + 1)
	case whole(lo) < whole(hi):
		r = lo[:rankWhole] + fractionBetween(lo[rankWhole:], "")
	default:
		r = lo[:rankWhole] + fractionBetween(lo[rankWhole:], hi[rankWhole:])
	}
	return r, len(r) <= maxRankLen && validRank(r)
}

// fractionBetween is a fraction after lo ("" is zero) and before hi ("" is
// one), about half-way.
func fractionBetween(lo, hi string) string {
	var out strings.Builder
	bounded := hi != ""
	for i := 0; ; i++ {
		a, b := 0, len(rankDigits)
		if i < len(lo) {
			a = strings.IndexByte(rankDigits, lo[i])
		}
		if bounded {
			b = 0
			if i < len(hi) {
				b = strings.IndexByte(rankDigits, hi[i])
			}
		}
		if b-a > 1 {
			out.WriteByte(rankDigits[(a+b)/2])
			return out.String()
		}
		out.WriteByte(rankDigits[a])
		// Below hi from this digit on: the rest has no upper bound.
		bounded = bounded && a == b
	}
}

// ---- storage ----------------------------------------------------------------

// Place is where an issue stands in its project's order: by rank, and at
// equal ranks newest first.
type Place struct {
	ID     string
	Rank   string
	Number int64
}

func (a Place) before(b Place) bool {
	return a.Rank < b.Rank || a.Rank == b.Rank && a.Number > b.Number
}

// RankPort is the storage of the order, on the same transaction as Port.
// Every read includes trashed issues.
type RankPort interface {
	// TopRank is the project's first rank, "" when it has no issue.
	TopRank(ctx context.Context, projectID string) (string, error)
	// Place reads where an issue of the project stands.
	Place(ctx context.Context, projectID, id string) (Place, bool, error)
	// Neighbour is the issue directly below at (above, when below is
	// false), leaving out the issue except.
	Neighbour(ctx context.Context, projectID string, at Place, below bool, except string) (Place, bool, error)
	SetRank(ctx context.Context, id, rank string) error
	// SpreadRanks gives the project's issues whole-number ranks one apart,
	// from after `from` on, keeping their order.
	SpreadRanks(ctx context.Context, projectID string, from int64) error
}

func rankPort(tx pipeline.Tx) RankPort { return tx.Port(PortIssues).(RankPort) }

// insertOnTop stores a new issue as the first of its project's order.
func insertOnTop(ctx context.Context, tx pipeline.Tx, i Issue, description json.RawMessage) error {
	p := rankPort(tx)
	top, err := p.TopRank(ctx, i.ProjectID)
	if err != nil {
		return err
	}
	var ok bool
	if i.Rank, ok = rankBetween("", top); !ok {
		if err := p.SpreadRanks(ctx, i.ProjectID, rankMiddle); err != nil {
			return err
		}
		i.Rank = wholeRank(rankMiddle)
	}
	return port(tx).InsertIssue(ctx, i, description)
}

// ---- issues.Reorder ---------------------------------------------------------

// Reorder moves an issue within its project's order: directly below the issue
// After, or directly above Before, each named by key or id. With both, it goes
// between them, moving as little as it can: a filtered list or a board column
// shows only some of the issues, and those between its two neighbours keep
// their side of it. A neighbour that is gone is left out; one in the trash
// still marks its place when named by id (a key finds live issues only). It is a field command: last write wins (AD-12).
type Reorder struct {
	orgCmd
	IssueID string `json:"issueId"`
	After   string `json:"after,omitempty"`
	Before  string `json:"before,omitempty"`
}

func (c *Reorder) Action() string        { return CmdReorder }
func (c *Reorder) Target() access.Target { return c.target(KindIssue, c.IssueID) }

// History: the order belongs to the project, not to the issue's own state, so
// a move makes no version and restoring a version moves nothing.
func (c *Reorder) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }

// IssueReordered is issues.Reorder's result. Respread reports that the whole
// project got new ranks, in the same order: ranks read earlier are outdated.
type IssueReordered struct {
	Issue
	Respread bool `json:"respread,omitempty"`
}

type reorderResult struct {
	id       string
	respread bool
}

func (r reorderResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	i, err := liveIssue(ctx, port(tx), r.id)
	if err != nil {
		return nil, err
	}
	return IssueReordered{Issue: i, Respread: r.respread}, nil
}

func reorder(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *Reorder) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	i, err := liveIssue(ctx, port(tx), c.IssueID)
	if err != nil {
		return nil, err
	}
	at := Place{ID: i.ID, Rank: i.Rank, Number: i.Number}
	gap, err := c.gap(ctx, tx, i.ProjectID, at)
	if err != nil {
		return nil, err
	}
	if gap.holds(at) {
		return reorderResult{id: i.ID}, nil
	}
	p := rankPort(tx)
	rank, ok := rankBetween(gap.above.Rank, gap.below.Rank)
	if !ok {
		if rank, err = respread(ctx, p, i.ProjectID, gap); err != nil {
			return nil, err
		}
	}
	if err := p.SetRank(ctx, i.ID, rank); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return reorderResult{id: i.ID, respread: !ok}, nil
}

// gap is a place to move to: between two issues next to each other in the
// order, either missing (a zero Place) at an end of it.
type gap struct{ above, below Place }

func (g gap) holds(at Place) bool {
	return (g.above.ID == "" || g.above.before(at)) && (g.below.ID == "" || at.before(g.below))
}

// gap finds where the command's neighbours put the issue now standing at.
func (c *Reorder) gap(ctx context.Context, tx pipeline.Tx, projectID string, at Place) (gap, error) {
	after, err := c.neighbour(ctx, tx, projectID, c.After)
	if err != nil {
		return gap{}, err
	}
	before, err := c.neighbour(ctx, tx, projectID, c.Before)
	if err != nil {
		return gap{}, err
	}
	useAfter := after.ID != ""
	if useAfter && before.ID != "" && after.before(before) {
		between := gap{above: after, below: before}
		if between.holds(at) {
			return between, nil
		}
		// Coming from below, it stops directly above Before.
		useAfter = at.before(after)
	}
	p := rankPort(tx)
	switch {
	case useAfter:
		below, _, err := p.Neighbour(ctx, projectID, after, true, at.ID)
		return gap{above: after, below: below}, err
	case before.ID != "":
		above, _, err := p.Neighbour(ctx, projectID, before, false, at.ID)
		return gap{above: above, below: before}, err
	case strings.TrimSpace(c.After+c.Before) == "":
		return gap{}, shared.Invalid("place", "give after, before or both: the issues to move it next to")
	}
	return gap{}, pipeline.Errorf(pipeline.CodeNotFound, "the issues to move it next to are not in this project").
		WithDetails(map[string]any{"reason": "place"})
}

// neighbour is where the issue named by key or id stands; a zero Place when
// none is named or it is not an issue of the project.
func (c *Reorder) neighbour(ctx context.Context, tx pipeline.Tx, projectID, ref string) (Place, error) {
	id := strings.TrimSpace(ref)
	if id == "" {
		return Place{}, nil
	}
	if !shared.IsUUIDv7(id) {
		found, ok, err := port(tx).IssueIDByKey(ctx, strings.ToUpper(id))
		if err != nil || !ok {
			return Place{}, err
		}
		id = found
	}
	if id == c.IssueID {
		return Place{}, shared.Invalid("place", "an issue cannot be moved next to itself")
	}
	at, _, err := rankPort(tx).Place(ctx, projectID, id)
	return at, err
}

// respread spreads the project's ranks and returns the rank inside the gap.
// Only the moved issue counts as changed: the others keep their order, and
// their revision with it.
func respread(ctx context.Context, p RankPort, projectID string, g gap) (string, error) {
	if err := p.SpreadRanks(ctx, projectID, rankMiddle); err != nil {
		return "", err
	}
	above, _, err := p.Place(ctx, projectID, g.above.ID)
	if err != nil {
		return "", err
	}
	below, _, err := p.Place(ctx, projectID, g.below.ID)
	if err != nil {
		return "", err
	}
	rank, ok := rankBetween(above.Rank, below.Rank)
	if !ok {
		return "", fmt.Errorf("issues: no rank between %q and %q after spreading", above.Rank, below.Rank)
	}
	return rank, nil
}
