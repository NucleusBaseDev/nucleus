package issues

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// QuietAfter is how long a claim's holder may write nothing to the issue
// before the claim is quiet. The server hears from an agent only when it
// writes, so a quiet claim doesn't prove that the work stopped.
const QuietAfter = 12 * time.Hour

// MaxPlaceLen caps a claim's place, in characters.
const MaxPlaceLen = 200

// Claim says who is working on an issue, where, and since when.
type Claim struct {
	// Holder names who holds the claim: the agent's identifier, else the user,
	// with the client for an agent.
	Holder string `json:"holder"`
	// UserID and User are the user who claimed the issue, or whose agent did.
	// Both are "" for a claim made from an old "Claimed by" text.
	UserID string `json:"userId"`
	User   string `json:"user"`
	// Kind is user or agent, as access.ActorKind spells them.
	Kind string `json:"kind"`
	// Client is the agent's client name, "" for a person.
	Client string `json:"client"`
	// Agent is the identifier the agent gave itself, "" for none.
	Agent string `json:"agent"`
	// Place is where the work is done, such as a branch; "" when not said.
	Place     string    `json:"place"`
	ClaimedAt time.Time `json:"claimedAt"`
	// LastWriteAt is the holder's last write to the issue.
	LastWriteAt time.Time `json:"lastWriteAt"`
	// Quiet is whether the holder had written nothing for QuietAfter when the
	// claim was read.
	Quiet bool `json:"quiet"`
}

// ReadClaim completes a stored claim with what depends on the reader's time.
func ReadClaim(c Claim) *Claim {
	c.Holder = c.Agent
	if c.Holder == "" {
		c.Holder = access.Actor{Kind: access.ActorKind(c.Kind), Name: c.User, Client: c.Client}.Label()
	}
	c.Quiet = c.QuietAt(now())
	return &c
}

// claimValue is the claim as a recorded value: its holder and place.
func claimValue(c *Claim) *pipeline.FieldValue {
	if c == nil {
		return nil
	}
	text := ReadClaim(*c).Holder
	if c.Place != "" {
		text += ", " + c.Place
	}
	return pipeline.TextValue(text)
}

// QuietAt reports whether the claim is quiet at t: exactly QuietAfter counts.
func (c Claim) QuietAt(t time.Time) bool { return t.Sub(c.LastWriteAt) >= QuietAfter }

// heldBy reports whether the actor is the claim's holder. Agents of one user
// are told apart by the identifier each gives itself, which nobody checks:
// it keeps agents out of each other's way, not intruders out.
func (c Claim) heldBy(a access.Actor) bool {
	switch {
	case c.Kind != string(a.Kind) || c.Agent != a.Agent:
		return false
	case c.UserID == "":
		return c.Agent != "" // From an old text: the identifier is all there is.
	case c.Agent != "":
		return c.UserID == a.UserID
	}
	return c.UserID == a.UserID && c.Client == a.Client
}

// writtenBy reports whether a write by the actor may be the holder's. One
// without an identifier counts when the user and client fit: a claim that
// wrongly looks active does less harm than one that wrongly looks quiet.
func (c Claim) writtenBy(a access.Actor) bool {
	unnamed := a.Agent == "" && c.UserID != "" && c.UserID == a.UserID && c.Kind == string(a.Kind) && c.Client == a.Client
	return unnamed || c.heldBy(a)
}

// refusal says who holds the issue, where and since when, and what the actor
// can do about it.
func (c Claim) refusal(key string, a access.Actor) error {
	who := c.Holder
	if c.Agent != "" && c.User != "" {
		who += " (user " + c.User + ")"
	}
	if c.Place != "" {
		who += ", in " + c.Place
	}
	msg := fmt.Sprintf("%s is claimed by %s, since %s", key, who, c.ClaimedAt.UTC().Format(time.RFC3339))
	switch {
	case c.heldBy(a):
		msg += "; that is you, in another place: release it first, then claim it here"
	case c.Quiet:
		msg += fmt.Sprintf("; the holder has written nothing to it since %s, so a claim with takeOver can take it", c.LastWriteAt.UTC().Format(time.RFC3339))
	}
	return shared.Conflict("claimed", "%s", msg).WithDetails(map[string]any{"reason": "claimed", "claim": c})
}

// ClaimPort stores claims.
type ClaimPort interface {
	// Claim reads the issue's claim, nil for none.
	Claim(ctx context.Context, issueID string) (*Claim, error)
	// SetClaim stores the claim in place of any other.
	SetClaim(ctx context.Context, issueID string, c Claim) error
	ClearClaim(ctx context.Context, issueID string) error
	// TouchClaim sets the time of the holder's last write.
	TouchClaim(ctx context.Context, issueID string, at time.Time) error
}

func claimPort(tx pipeline.Tx) ClaimPort { return tx.Port(PortIssues).(ClaimPort) }

// claimActivity keeps the time of the holder's last write to the issue. It
// leaves the issue's own row alone: nothing about the issue changed.
type claimActivity struct{}

func (claimActivity) Written(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, item pipeline.ItemRef) error {
	p := claimPort(tx)
	held, err := p.Claim(ctx, item.ID)
	if err != nil || held == nil || !held.writtenBy(c.Actor) {
		return err
	}
	return p.TouchClaim(ctx, item.ID, now())
}

// claimCmd is a claim command: it changes the issue (its revision and
// activity), with no version, since a restore never brings a claim back.
type claimCmd struct {
	orgCmd
	IssueID string `json:"issueId"`
}

func (c *claimCmd) Target() access.Target           { return c.target(KindIssue, c.IssueID) }
func (c *claimCmd) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }

// ---- issues.ClaimIssue ------------------------------------------------------

// ClaimIssue makes the actor the issue's holder. Claiming again keeps the
// claim's time. An issue that someone else holds is refused, unless TakeOver
// asks for it: a person may then take any claim, an agent only a quiet one.
// The same identifier in another place is someone else: two sessions of one
// agent, on two branches.
type ClaimIssue struct {
	claimCmd
	// Place is where the work is done, such as a branch.
	Place    string `json:"place,omitempty"`
	TakeOver bool   `json:"takeOver,omitempty"`
}

func (c *ClaimIssue) Action() string { return CmdClaimIssue }

func claimIssue(ctx context.Context, tx pipeline.Tx, a access.Actor, c *ClaimIssue) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	place, err := cleanPlace(c.Place)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	if err := refuseDone(ctx, p, i); err != nil {
		return nil, err
	}
	next, changed, err := c.next(a, i, place)
	if err != nil {
		return nil, err
	}
	if err := claimPort(tx).SetClaim(ctx, i.ID, next); err != nil {
		return nil, err
	}
	if changed {
		c.RecordChange("claim", claimValue(i.Claim), claimValue(&next))
		c.changed(KindIssue, i.ID)
	}
	return issueResult{i.ID}, nil
}

// next is the claim the actor gets on the issue, and whether it says anything
// new; the refusal when someone else holds the issue.
func (c *ClaimIssue) next(a access.Actor, i Issue, place string) (Claim, bool, error) {
	t := now()
	next := Claim{UserID: a.UserID, User: a.Name, Kind: string(a.Kind), Client: a.Client, Agent: a.Agent, Place: place, ClaimedAt: t, LastWriteAt: t}
	old := i.Claim
	if old == nil {
		return next, true, nil
	}
	// A place that isn't named doesn't tell two sessions apart.
	if old.heldBy(a) && (place == "" || old.Place == "" || place == old.Place) {
		next.ClaimedAt = old.ClaimedAt
		if place == "" {
			next.Place = old.Place
		}
		return next, next.Place != old.Place || next.UserID != old.UserID || next.Client != old.Client, nil
	}
	if !c.TakeOver || (a.Kind == access.KindAgent && !old.QuietAt(t)) {
		return Claim{}, false, old.refusal(i.Key, a)
	}
	return next, true, nil
}

// CleanAgent and CutPlace fit an old text's parts to a claim: they drop what
// a new claim would be refused for.
func CleanAgent(s string) string { return shared.CleanAgent(s) }

func CutPlace(s string) string { return shared.CleanLabel(s, MaxPlaceLen) }

func cleanPlace(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case utf8.RuneCountInString(s) > MaxPlaceLen:
		return "", shared.Invalid("place", "place is over %d characters", MaxPlaceLen)
	case shared.CleanLabel(s, MaxPlaceLen) != s:
		return "", shared.Invalid("place", "place contains a control or invisible character")
	}
	return s, nil
}

// refuseDone refuses a claim on an issue whose work is over.
func refuseDone(ctx context.Context, p CatalogLists, i Issue) error {
	statuses, err := p.Statuses(ctx, i.ProjectID)
	if err != nil {
		return err
	}
	for _, s := range statuses {
		if s.ID == i.StatusID && s.Category == CategoryDone {
			return shared.Conflict("done", "%s is in %s: move it to an open status before claiming it", i.Key, s.Name)
		}
	}
	return nil
}

// ---- issues.ReleaseIssue ----------------------------------------------------

// ReleaseIssue ends the issue's claim. An agent ends only its own, wherever it
// made it; a person ends any. An issue nobody claimed stays as it is.
type ReleaseIssue struct{ claimCmd }

func (c *ReleaseIssue) Action() string { return CmdReleaseIssue }

func releaseIssue(ctx context.Context, tx pipeline.Tx, a access.Actor, c *ReleaseIssue) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	i, err := liveIssue(ctx, port(tx), c.IssueID)
	if err != nil {
		return nil, err
	}
	if i.Claim == nil {
		return issueResult{i.ID}, nil
	}
	if a.Kind == access.KindAgent && !i.Claim.heldBy(a) {
		return nil, i.Claim.refusal(i.Key, a)
	}
	if err := claimPort(tx).ClearClaim(ctx, i.ID); err != nil {
		return nil, err
	}
	c.RecordChange("claim", claimValue(i.Claim), nil)
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}
