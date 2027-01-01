package issues

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

func init() {
	// AD-4: project creation is an Admin action; creating issues and their
	// field and content commands are Editor actions. Root passes through
	// the access bypass.
	pipeline.Register(CmdCreateProject, access.RoleAdmin, createProject)
	pipeline.Register(CmdCreateIssue, access.RoleEditor, createIssue)
	pipeline.Register(CmdCreateIssues, access.RoleEditor, createIssues)
	pipeline.Register(CmdSetStatus, access.RoleEditor, setStatus)
	pipeline.Register(CmdSetType, access.RoleEditor, setType)
	pipeline.Register(CmdSetPriority, access.RoleEditor, setPriority)
	pipeline.Register(CmdSetTitle, access.RoleEditor, setTitle)
	pipeline.Register(CmdSetAssignee, access.RoleEditor, setAssignee)
	pipeline.Register(CmdChangeLabels, access.RoleEditor, changeLabels)
	pipeline.Register(CmdSetDueDate, access.RoleEditor, setDueDate)
	pipeline.Register(CmdSetParent, access.RoleEditor, setParent)
	pipeline.Register(CmdClaimIssue, access.RoleEditor, claimIssue)
	pipeline.Register(CmdReleaseIssue, access.RoleEditor, releaseIssue)
	pipeline.Register(CmdUpdateDescription, access.RoleEditor, updateDescription)
	pipeline.Register(CmdUpdateDescriptionSection, access.RoleEditor, updateDescriptionSection)
	pipeline.Register(CmdCheckCriteria, access.RoleEditor, checkCriteria)
	pipeline.RegisterRevisions(KindProject, revisions{})
	pipeline.RegisterRevisions(KindIssue, revisions{})
	pipeline.RegisterWritten(KindIssue, claimActivity{})
}

var now = func() time.Time { return time.Now().UTC() }

func port(tx pipeline.Tx) Port { return tx.Port(PortIssues).(Port) }

// emptyDoc is the description of an issue created without one.
var emptyDoc = json.RawMessage(`{"content":[],"schemaVersion":1}`)

// orgCmd holds what every issues command shares: the org file it writes, its
// version policy, no audit row, and the items its handler changed.
type orgCmd struct {
	OrgID string `json:"orgId"`

	affected []pipeline.ItemRef
	// The trees the handler stored, handed to the derived-data step (AD-24).
	pipeline.ContentWrites
	// The undo the versions hook records for an agent write (AD-34).
	pipeline.VersionInverse
	// The values the handler changed, for the activity.
	pipeline.FieldChanges
}

func (c *orgCmd) File() pipeline.FileRef                          { return pipeline.OrgFile(c.OrgID) }
func (c *orgCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return c.affected, nil }
func (c *orgCmd) MutatesItem() bool                               { return true }

// History: an item write is versioned when an agent makes it (AD-11); a
// user's autosave or field change never is.
func (c *orgCmd) History() pipeline.HistoryPolicy { return pipeline.HistoryContent }
func (c *orgCmd) Audit() string                   { return "" }

func (c *orgCmd) target(kind, id string) access.Target {
	return access.Target{Kind: kind, ID: id, OrgID: c.OrgID}
}

func (c *orgCmd) changed(kind, id string) {
	c.affected = append(c.affected, pipeline.ItemRef{Kind: kind, ID: id})
}

// ---- names ------------------------------------------------------------------

// cleanText trims a project name or issue title and checks it: 1 to max
// characters, not only invisible characters, no control characters.
func cleanText(s string, max int, field string) (string, error) {
	t := strings.TrimFunc(norm.NFC.String(s), shared.Invisible)
	switch n := utf8.RuneCountInString(t); {
	case n == 0 || strings.IndexFunc(t, func(r rune) bool { return !shared.Invisible(r) }) < 0:
		return "", shared.Invalid(field+"_empty", "%s is empty", field)
	case n > max:
		return "", shared.Invalid(field+"_long", "%s is over %d characters", field, max)
	case strings.ContainsFunc(t, unicode.IsControl):
		return "", shared.Invalid(field+"_control", "%s contains a control character", field)
	}
	return t, nil
}

// sameName compares status and type names as people do: ignoring case and
// surrounding or repeated spaces.
func sameName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(norm.NFC.String(a)), " "),
		strings.Join(strings.Fields(norm.NFC.String(b)), " "))
}

// ---- storage ----------------------------------------------------------------

// IssueLookup reads a live issue (its project live too).
type IssueLookup interface {
	Issue(ctx context.Context, id string) (Issue, bool, error)
}

// FieldPort sets one field of an issue.
type FieldPort interface {
	SetTitle(ctx context.Context, id, title string) error
	// SetStatus sets the status; statusChangedAt and doneAt are stored as
	// given (nil clears them).
	SetStatus(ctx context.Context, id, statusID string, statusChangedAt, doneAt *time.Time) error
	SetType(ctx context.Context, id, typeID string) error
	SetPriority(ctx context.Context, id, priority string) error
	// SetAssignee stores the assignee's user id ("" clears it).
	SetAssignee(ctx context.Context, id, userID string) error
	// SetLabels adds and removes label ids on the issue.
	SetLabels(ctx context.Context, id string, add, remove []string) error
	// SetDueDate stores a YYYY-MM-DD date ("" clears it).
	SetDueDate(ctx context.Context, id, date string) error
}

func liveIssue(ctx context.Context, p IssueLookup, id string) (Issue, error) {
	i, ok, err := p.Issue(ctx, id)
	if err != nil {
		return Issue{}, err
	}
	if !ok {
		return Issue{}, shared.NotFound(KindIssue)
	}
	return i, nil
}

// derivedID is a UUIDv7 computed from a UUIDv7 (a project's or a command's
// id) and a label: that id's timestamp with hash bits for the rest, so a
// replayed create makes the same ids.
func derivedID(from, label string) string {
	u := uuid.MustParse(from)
	h := sha256.Sum256([]byte(from + "/" + label))
	copy(u[6:], h[:10])
	u[6] = 0x70 | (u[6] & 0x0f)
	u[8] = 0x80 | (u[8] & 0x3f)
	return u.String()
}

// ---- results ----------------------------------------------------------------

// issueResult is a command's result: the issue row as stored once every
// write step (the revision bumps included) ran.
type issueResult struct{ id string }

func (r issueResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	return liveIssue(ctx, port(tx), r.id)
}

// IssueWritten is the result of a description write (issues.CreateIssue,
// issues.UpdateDescription): the issue's row and the items whose link reads
// the write changed, so clients refresh only those.
type IssueWritten struct {
	Issue
	LinksChanged []pipeline.ItemRef `json:"linksChanged,omitempty"`
	Warnings     []string           `json:"warnings,omitempty"`
}

type contentResult struct {
	id       string
	w        *pipeline.ContentWrites
	warnings []string
}

func (r contentResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	i, err := liveIssue(ctx, port(tx), r.id)
	if err != nil {
		return nil, err
	}
	if i.Criteria, err = writtenCriteria(ctx, port(tx), i.ID); err != nil {
		return nil, err
	}
	return IssueWritten{Issue: i, LinksChanged: r.w.Changed(pipeline.DerivedLinks), Warnings: r.warnings}, nil
}
