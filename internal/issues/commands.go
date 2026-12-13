package issues

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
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
	pipeline.Register(CmdUpdateDescription, access.RoleEditor, updateDescription)
	pipeline.Register(CmdUpdateDescriptionSection, access.RoleEditor, updateDescriptionSection)
	pipeline.Register(CmdCheckCriteria, access.RoleEditor, checkCriteria)
	pipeline.RegisterRevisions(KindProject, revisions{})
	pipeline.RegisterRevisions(KindIssue, revisions{})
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

// ---- errors and validation --------------------------------------------------

func invalid(reason, format string, args ...any) *pipeline.Error {
	return pipeline.Errorf(pipeline.CodeValidation, format, args...).WithDetails(map[string]any{"reason": reason})
}

func conflict(reason, format string, args ...any) error {
	return pipeline.Errorf(pipeline.CodeConflict, format, args...).WithDetails(map[string]any{"reason": reason})
}

func notFound(kind string) error { return pipeline.Errorf(pipeline.CodeNotFound, "%s not found", kind) }

func idTaken() error { return conflict("id_taken", "the id names another item") }

func isUUIDv7(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id.String() == s && id[6]>>4 == 7 && id[8]&0xc0 == 0x80
}

func checkID(field, s string) error {
	if !isUUIDv7(s) {
		return invalid(field, "%s must be a lowercase UUIDv7", field)
	}
	return nil
}

// invisible: whitespace and format (Cf) characters, trimmed from names.
func invisible(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) }

// cleanText trims a project name or issue title and checks it: 1 to max
// characters, not only invisible characters, no control characters.
func cleanText(s string, max int, field string) (string, error) {
	t := strings.TrimFunc(norm.NFC.String(s), invisible)
	switch n := utf8.RuneCountInString(t); {
	case n == 0 || strings.IndexFunc(t, func(r rune) bool { return !invisible(r) }) < 0:
		return "", invalid(field+"_empty", "%s is empty", field)
	case n > max:
		return "", invalid(field+"_long", "%s is over %d characters", field, max)
	case strings.ContainsFunc(t, unicode.IsControl):
		return "", invalid(field+"_control", "%s contains a control character", field)
	}
	return t, nil
}

// ValidPrefix reports whether s is a key prefix: 2 to 10 characters of
// uppercase A–Z and 0–9, starting with a letter.
func ValidPrefix(s string) bool {
	if len(s) < 2 || len(s) > 10 || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// IssueKey is the display key PREFIX-N.
func IssueKey(prefix string, number int64) string { return fmt.Sprintf("%s-%d", prefix, number) }

// ParseKey splits a PREFIX-N key, case-insensitively; the prefix comes back
// uppercase.
func ParseKey(key string) (prefix string, number int64, ok bool) {
	p, n, found := strings.Cut(strings.ToUpper(strings.TrimSpace(key)), "-")
	if !found || !ValidPrefix(p) || n == "" || len(n) > 18 || n[0] == '0' {
		return "", 0, false
	}
	for _, c := range n {
		if c < '0' || c > '9' {
			return "", 0, false
		}
		number = number*10 + int64(c-'0')
	}
	return p, number, true
}

// canonicalContent validates a tree with doc.ParseJSON and returns its
// canonical JSON; an invalid tree is `validation` naming the node path, one
// over MaxContentBytes `too_large` (the kb.UpdatePageContent rules).
func canonicalContent(raw json.RawMessage) (json.RawMessage, error) {
	d, err := doc.ParseJSON(raw)
	if err != nil {
		var ve *doc.ValidationError
		if errors.As(err, &ve) {
			return nil, pipeline.Errorf(pipeline.CodeValidation, "content: %s", ve.Message).
				WithDetails(map[string]any{"reason": "content", "path": ve.Path})
		}
		return nil, err
	}
	b, err := doc.MarshalJSON(d)
	if err == nil && len(b) > MaxContentBytes {
		return nil, pipeline.Errorf(pipeline.CodeTooLarge, "content is over %d bytes", MaxContentBytes)
	}
	return b, err
}

// preparedJSON is a JSON tree's canonical form (or its error), computed
// before the write transaction by Precompute. It is not part of the payload.
type preparedJSON struct {
	done bool
	b    json.RawMessage
	err  error
}

func (p *preparedJSON) prepare(raw json.RawMessage) {
	if absent(raw) {
		return
	}
	p.b, p.err = canonicalContent(raw)
	p.done = true
}

// canonical is the prepared canonical form of raw, or computes it.
func (p *preparedJSON) canonical(raw json.RawMessage) (json.RawMessage, error) {
	if p.done {
		return p.b, p.err
	}
	return canonicalContent(raw)
}

func absent(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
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

// DefaultStatuses and DefaultTypes are what every new project gets.
var (
	DefaultStatuses = []struct{ Name, Category string }{
		{"Backlog", CategoryBacklog},
		{"Todo", CategoryUnstarted},
		{"In progress", CategoryStarted},
		{"Review", CategoryStarted},
		{"Done", CategoryDone},
	}
	DefaultTypes = []string{"Task", "Bug", "Feature"}
)

// rank is the i-th default fractional-index rank (AD-12).
func rank(i int) string { return fmt.Sprintf("a%d", i) }

// rankKey is the stored order of the i-th status or type: fixed width, so
// it sorts as text. (rank, the older form, still names derived ids.)
func rankKey(i int) string { return fmt.Sprintf("r%04d", i) }

// ---- lookups ----------------------------------------------------------------

func liveProject(ctx context.Context, p Port, id string) (Project, error) {
	pr, ok, err := p.Project(ctx, id)
	if err != nil {
		return Project{}, err
	}
	if !ok {
		return Project{}, notFound(KindProject)
	}
	return pr, nil
}

func liveIssue(ctx context.Context, p Port, id string) (Issue, error) {
	i, ok, err := p.Issue(ctx, id)
	if err != nil {
		return Issue{}, err
	}
	if !ok {
		return Issue{}, notFound(KindIssue)
	}
	return i, nil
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
	return IssueWritten{Issue: i, LinksChanged: r.w.Changed(pipeline.DerivedLinks), Warnings: r.warnings}, nil
}

// ProjectResult is issues.CreateProject's result: the project with its
// statuses and types.
type ProjectResult struct {
	Project
	Statuses []Status    `json:"statuses"`
	Types    []IssueType `json:"types"`
	Labels   []Label     `json:"labels"`
}

type projectResult struct{ id string }

func (r projectResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	p := port(tx)
	pr, err := liveProject(ctx, p, r.id)
	if err != nil {
		return nil, err
	}
	st, err := p.Statuses(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	ty, err := p.Types(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	lb, err := p.Labels(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	return ProjectResult{Project: pr, Statuses: st, Types: ty, Labels: lb}, nil
}

// ---- issues.CreateProject ---------------------------------------------------

// CreateProject creates a project in a workspace with an immutable key
// prefix, unique in the org, plus the default statuses and types. It is
// idempotent by ProjectID (AD-13).
type CreateProject struct {
	orgCmd
	ProjectID   string `json:"projectId"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	KeyPrefix   string `json:"keyPrefix"`
}

func (c *CreateProject) Action() string        { return CmdCreateProject }
func (c *CreateProject) Target() access.Target { return c.target("workspace", c.WorkspaceID) }

func createProject(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateProject) (any, error) {
	if err := checkID("projectId", c.ProjectID); err != nil {
		return nil, err
	}
	if err := checkID("workspaceId", c.WorkspaceID); err != nil {
		return nil, err
	}
	name, err := cleanText(c.Name, MaxProjectNameLen, "name")
	if err != nil {
		return nil, err
	}
	if !ValidPrefix(c.KeyPrefix) {
		return nil, invalid("prefix_invalid", "keyPrefix must be 2–10 characters of A–Z and 0–9, starting with a letter")
	}
	p := port(tx)
	if pr, exists, err := p.Project(ctx, c.ProjectID); err != nil {
		return nil, err
	} else if exists && pr.WorkspaceID == c.WorkspaceID && pr.KeyPrefix == c.KeyPrefix && pr.Name == name {
		return projectResult{pr.ID}, nil
	}
	if used, err := p.ProjectIDUsed(ctx, c.ProjectID); err != nil {
		return nil, err
	} else if used {
		return nil, idTaken()
	}
	if live, err := p.WorkspaceLive(ctx, c.WorkspaceID); err != nil {
		return nil, err
	} else if !live {
		return nil, notFound("workspace")
	}
	if taken, err := p.PrefixTaken(ctx, c.KeyPrefix); err != nil {
		return nil, err
	} else if taken {
		return nil, conflict("prefix_taken", "the key prefix %s is already used in this organization", c.KeyPrefix)
	}
	t := now()
	pr := Project{
		ID: c.ProjectID, WorkspaceID: c.WorkspaceID, Name: name, KeyPrefix: c.KeyPrefix,
		CreatedBy: a.UserID, CreatedAt: t, UpdatedAt: t,
	}
	// The project copies the templates in effect for its workspace and owns
	// the copies (FR-16): a later template change leaves it alone.
	at := settings.Scope{OrgID: tx.File().OrgID, WorkspaceID: c.WorkspaceID}
	st, err := settings.ResolveTx(ctx, tx, settings.KeyStatusTemplate, at)
	if err != nil {
		return nil, err
	}
	tt, err := settings.ResolveTx(ctx, tx, settings.KeyTypeTemplate, at)
	if err != nil {
		return nil, err
	}
	stTemplate, err := settings.DecodeStatusTemplate(st.Value)
	if err != nil {
		return nil, err
	}
	ttTemplate, err := settings.DecodeTypeTemplate(tt.Value)
	if err != nil {
		return nil, err
	}
	statuses := make([]Status, len(stTemplate))
	for i, s := range stTemplate {
		statuses[i] = Status{ID: derivedID(pr.ID, "status/"+rank(i)), ProjectID: pr.ID, Name: s.Name, Category: s.Category, Rank: rankKey(i)}
	}
	types := make([]IssueType, len(ttTemplate))
	for i, n := range ttTemplate {
		types[i] = IssueType{ID: derivedID(pr.ID, "type/"+rank(i)), ProjectID: pr.ID, Name: n.Name, Rank: rankKey(i)}
	}
	if err := p.InsertProject(ctx, pr, statuses, types); err != nil {
		return nil, err
	}
	c.changed(KindProject, pr.ID)
	return projectResult{pr.ID}, nil
}

// ---- issues.CreateIssue -----------------------------------------------------

// CreateIssue creates an issue in a project with the next number and an
// optional description, as a tree or as Markdown (an empty one otherwise).
// It is idempotent by IssueID (AD-13): the same issue comes back with its
// key, and no second number is taken.
type CreateIssue struct {
	orgCmd
	IssueID   string `json:"issueId"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	StatusID  string `json:"statusId,omitempty"`
	TypeID    string `json:"typeId,omitempty"`
	// Status and Type name the status and type by name or id, instead of
	// StatusID and TypeID.
	Status      string          `json:"status,omitempty"`
	Type        string          `json:"type,omitempty"`
	Priority    string          `json:"priority,omitempty"` // "none" when empty
	Description json.RawMessage `json:"description,omitempty"`
	// Markdown is the description as Markdown, instead of Description.
	Markdown *string `json:"markdown,omitempty"`
	// Parent makes the new issue a sub-issue of an issue of the project,
	// named by key or id (FR-42), checked as issues.SetParent checks it.
	Parent string `json:"parent,omitempty"`
	// Today creates an issue assigned to the actor and due on their current calendar date.
	Today bool `json:"today,omitempty"`

	json preparedJSON
}

// Precompute validates a JSON description before the write transaction
// (BEN-7).
func (c *CreateIssue) Precompute() {
	if c.Markdown == nil {
		c.json.prepare(c.Description)
	}
}

func (c *CreateIssue) Action() string        { return CmdCreateIssue }
func (c *CreateIssue) Target() access.Target { return c.target(KindProject, c.ProjectID) }

// ChangesContent: a created issue's description is new, so it starts at
// content_revision 1.
func (c *CreateIssue) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindIssue }

func createIssue(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateIssue) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	if err := checkID("projectId", c.ProjectID); err != nil {
		return nil, err
	}
	title, err := cleanText(c.Title, MaxTitleLen, "title")
	if err != nil {
		return nil, err
	}
	p := port(tx)
	if i, exists, err := p.Issue(ctx, c.IssueID); err != nil {
		return nil, err
	} else if exists && i.ProjectID == c.ProjectID {
		return issueResult{i.ID}, nil
	}
	switch {
	case c.StatusID != "" && c.Status != "":
		return nil, invalid("status", "give status or statusId, not both")
	case c.TypeID != "" && c.Type != "":
		return nil, invalid("type", "give type or typeId, not both")
	}
	priority := PriorityNone
	if c.Priority != "" {
		if priority, err = namedPriority(c.Priority); err != nil {
			return nil, err
		}
	}
	description := emptyDoc
	if !absent(c.Description) {
		if c.Markdown != nil {
			return nil, bothDescriptions()
		}
		if description, err = c.json.canonical(c.Description); err != nil {
			return nil, err
		}
	}
	if used, err := p.IssueIDUsed(ctx, c.IssueID); err != nil {
		return nil, err
	} else if used {
		return nil, idTaken()
	}
	pr, err := liveProject(ctx, p, c.ProjectID)
	if err != nil {
		return nil, err
	}
	statuses, err := p.Statuses(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	types, err := p.Types(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	var status Status
	if c.Status != "" {
		status, err = namedStatus(statuses, c.Status)
	} else {
		status, err = pickStatus(statuses, c.StatusID)
	}
	if err != nil {
		return nil, err
	}
	var typeID string
	if c.Type != "" {
		typeID, err = namedType(types, c.Type)
	} else {
		typeID, err = pickType(types, c.TypeID)
	}
	if err != nil {
		return nil, err
	}
	var parentID string
	if ref := strings.TrimSpace(c.Parent); ref != "" {
		parent, err := parentIssue(ctx, p, a, c.OrgID, pr.ID, ref)
		if err != nil {
			return nil, err
		}
		parentID = parent.ID
	}
	var warnings []string
	if c.Markdown != nil {
		if description, err = fromMarkdown(ctx, p, a, c.OrgID, pr.WorkspaceID, c.IssueID, nil, *c.Markdown, &warnings); err != nil {
			return nil, err
		}
	}
	number, err := p.TakeNumber(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	t := now()
	i := Issue{
		ID: c.IssueID, ProjectID: pr.ID, Number: number, Title: title, StatusID: status.ID, TypeID: typeID,
		Priority: priority, ParentID: parentID, CreatedBy: a.UserID, CreatedAt: t, UpdatedAt: t,
	}
	// The creator is eligible only if they are a current project member.
	// This includes an agent's token owner, and excludes root.
	if solo, err := p.SoloMode(ctx); err != nil {
		return nil, err
	} else if (solo || c.Today) && !a.Root {
		members, err := p.ProjectMembers(ctx, pr.ID)
		if err != nil {
			return nil, err
		}
		for _, member := range members {
			if member.UserID == a.UserID {
				i.AssigneeID = a.UserID
				break
			}
		}
	}
	if c.Today {
		if i.AssigneeID == "" {
			return nil, invalid("assignee", "creator is not a project member")
		}
		zone, err := p.UserTimeZone(ctx, a.UserID)
		if err != nil {
			return nil, err
		}
		i.DueDate, err = calendarDate(t, zone)
		if err != nil {
			return nil, err
		}
	}
	if status.Category == CategoryDone {
		i.DoneAt = &t
	}
	if err := checkFileRefs(ctx, p, a, c.OrgID, i.ID, nil, description); err != nil {
		return nil, err
	}
	if err := p.InsertIssue(ctx, i, description); err != nil {
		return nil, err
	}
	// The project's row changed too: its counter moved on.
	c.changed(KindIssue, i.ID)
	c.changed(KindProject, pr.ID)
	c.Wrote(pipeline.ItemRef{Kind: KindIssue, ID: i.ID}, description)
	return contentResult{i.ID, &c.ContentWrites, warnings}, nil
}

func validStatuses(statuses []Status) []map[string]any {
	out := make([]map[string]any, len(statuses))
	for i, s := range statuses {
		out[i] = map[string]any{"id": s.ID, "name": s.Name, "category": s.Category}
	}
	return out
}

func unknownStatus(statuses []Status, field, ref string) error {
	e := invalid("status", "%s %q is not a status of this project", field, ref)
	return e.WithDetails(map[string]any{"reason": "status", "valid": validStatuses(statuses)})
}

func unknownType(types []IssueType, field, ref string) error {
	valid := make([]map[string]any, len(types))
	for i, t := range types {
		valid[i] = map[string]any{"id": t.ID, "name": t.Name}
	}
	e := invalid("type", "%s %q is not a type of this project", field, ref)
	return e.WithDetails(map[string]any{"reason": "type", "valid": valid})
}

// sameName compares status and type names as people do: ignoring case and
// surrounding or repeated spaces.
func sameName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(norm.NFC.String(a)), " "),
		strings.Join(strings.Fields(norm.NFC.String(b)), " "))
}

// namedStatus is the status with the id or name ref; `validation` listing
// the valid ones otherwise (FR-59).
func namedStatus(statuses []Status, ref string) (Status, error) {
	for _, s := range statuses {
		if s.ID == ref {
			return s, nil
		}
	}
	for _, s := range statuses {
		if sameName(s.Name, ref) {
			return s, nil
		}
	}
	return Status{}, unknownStatus(statuses, "status", ref)
}

// namedType is namedStatus for types.
func namedType(types []IssueType, ref string) (string, error) {
	for _, t := range types {
		if t.ID == ref {
			return t.ID, nil
		}
	}
	for _, t := range types {
		if sameName(t.Name, ref) {
			return t.ID, nil
		}
	}
	return "", unknownType(types, "type", ref)
}

// pickStatus returns the status with the id, or the first unstarted one when
// id is empty. An unknown status is `validation` listing the valid ones
// (FR-59).
func pickStatus(statuses []Status, id string) (Status, error) {
	for _, s := range statuses {
		if (id == "" && s.Category == CategoryUnstarted) || (id != "" && s.ID == id) {
			return s, nil
		}
	}
	if id == "" && len(statuses) > 0 {
		return statuses[0], nil
	}
	return Status{}, unknownStatus(statuses, "statusId", id)
}

func pickType(types []IssueType, id string) (string, error) {
	for _, t := range types {
		if id == "" || t.ID == id {
			return t.ID, nil
		}
	}
	return "", unknownType(types, "typeId", id)
}

// ---- issues.SetStatus -------------------------------------------------------

// SetStatus is a field command: last write wins, no stale check (AD-12). A
// change of status category records statusChangedAt and doneAt (AD-22).
type SetStatus struct {
	orgCmd
	IssueID  string `json:"issueId"`
	StatusID string `json:"statusId,omitempty"`
	// Status names the status by name or id, instead of StatusID.
	Status string `json:"status,omitempty"`
}

func (c *SetStatus) Action() string        { return CmdSetStatus }
func (c *SetStatus) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setStatus(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetStatus) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	if c.StatusID != "" && c.Status != "" {
		return nil, invalid("status", "give status or statusId, not both")
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	statuses, err := p.Statuses(ctx, i.ProjectID)
	if err != nil {
		return nil, err
	}
	want := c.StatusID
	if c.Status != "" {
		s, err := namedStatus(statuses, c.Status)
		if err != nil {
			return nil, err
		}
		want = s.ID
	}
	var from, to *Status
	for k := range statuses {
		if statuses[k].ID == i.StatusID {
			from = &statuses[k]
		}
		if statuses[k].ID == want {
			to = &statuses[k]
		}
	}
	if to == nil {
		return nil, unknownStatus(statuses, "statusId", want)
	}
	if to.ID == i.StatusID {
		return issueResult{i.ID}, nil
	}
	changedAt, doneAt := i.StatusChangedAt, i.DoneAt
	if from == nil || from.Category != to.Category {
		t := now()
		changedAt = &t
		doneAt = nil
		if to.Category == CategoryDone {
			doneAt = &t
		}
	}
	if err := p.SetStatus(ctx, i.ID, to.ID, changedAt, doneAt); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// ---- issues.SetType ---------------------------------------------------------

// SetType moves an issue to another type of its project (BEN-21). It is a
// field command: last write wins (AD-12).
type SetType struct {
	orgCmd
	IssueID string `json:"issueId"`
	TypeID  string `json:"typeId,omitempty"`
	// Type names the type by name or id, instead of TypeID.
	Type string `json:"type,omitempty"`
}

func (c *SetType) Action() string        { return CmdSetType }
func (c *SetType) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setType(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetType) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	switch {
	case c.TypeID != "" && c.Type != "":
		return nil, invalid("type", "give type or typeId, not both")
	case c.TypeID == "" && c.Type == "":
		return nil, invalid("type", "give type or typeId")
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	types, err := p.Types(ctx, i.ProjectID)
	if err != nil {
		return nil, err
	}
	var to string
	if c.Type != "" {
		to, err = namedType(types, c.Type)
	} else {
		to, err = pickType(types, c.TypeID)
	}
	if err != nil {
		return nil, err
	}
	if to == i.TypeID {
		return issueResult{i.ID}, nil
	}
	if err := p.SetType(ctx, i.ID, to); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// ---- issues.SetPriority -----------------------------------------------------

// SetPriority sets an issue's priority (BEN-20). It is a field command: last
// write wins (AD-12).
type SetPriority struct {
	orgCmd
	IssueID  string `json:"issueId"`
	Priority string `json:"priority"`
}

func (c *SetPriority) Action() string        { return CmdSetPriority }
func (c *SetPriority) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setPriority(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetPriority) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	to, err := namedPriority(c.Priority)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	if to == i.Priority {
		return issueResult{i.ID}, nil
	}
	if err := p.SetPriority(ctx, i.ID, to); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// namedPriority is the priority named ref, compared as sameName does;
// `validation` listing the valid ones otherwise.
func namedPriority(ref string) (string, error) {
	for _, v := range Priorities {
		if sameName(ref, v) {
			return v, nil
		}
	}
	return "", invalid("priority", "priority %q is not one of %s", ref, strings.Join(Priorities, ", ")).
		WithDetails(map[string]any{"reason": "priority", "valid": Priorities})
}

// ---- issues.SetAssignee -----------------------------------------------------

// SetAssignee assigns an issue to one of its project's members, or clears
// the assignee when both fields are empty (BEN-40). It is a field command:
// last write wins (AD-12).
type SetAssignee struct {
	orgCmd
	IssueID    string `json:"issueId"`
	AssigneeID string `json:"assigneeId,omitempty"`
	// Assignee names the member by username or user id, instead of AssigneeID.
	Assignee string `json:"assignee,omitempty"`
}

func (c *SetAssignee) Action() string        { return CmdSetAssignee }
func (c *SetAssignee) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setAssignee(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetAssignee) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	if c.AssigneeID != "" && c.Assignee != "" {
		return nil, invalid("assignee", "give assignee or assigneeId, not both")
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	ref := c.AssigneeID + c.Assignee
	to := ""
	if ref != "" && ref != i.AssigneeID {
		members, err := p.ProjectMembers(ctx, i.ProjectID)
		if err != nil {
			return nil, err
		}
		m, ok := namedMember(members, ref, c.Assignee != "")
		if !ok {
			return nil, unknownMember(members, ref)
		}
		to = m.UserID
	} else if ref != "" {
		to = ref
	}
	if to == i.AssigneeID {
		return issueResult{i.ID}, nil
	}
	if err := p.SetAssignee(ctx, i.ID, to); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// namedMember is the member with the user id ref, or (byName) the username
// ref, case ignored.
func namedMember(members []Member, ref string, byName bool) (Member, bool) {
	for _, m := range members {
		if m.UserID == ref {
			return m, true
		}
	}
	if byName {
		for _, m := range members {
			if strings.EqualFold(m.Username, strings.TrimSpace(ref)) {
				return m, true
			}
		}
	}
	return Member{}, false
}

func unknownMember(members []Member, ref string) error {
	valid := make([]string, len(members))
	for k, m := range members {
		valid[k] = m.Username
	}
	return invalid("assignee", "%q is not a member of this project", ref).
		WithDetails(map[string]any{"reason": "assignee", "valid": valid})
}

// ---- issues.ChangeLabels ----------------------------------------------------

// MaxLabelChange caps the labels one ChangeLabels adds or removes.
const MaxLabelChange = 100

// ChangeLabels adds and removes labels of the issue's project, by name or
// id, in one write (BEN-41): a board move that replaces one label with
// another is one command, and two clients adding labels at once never
// erase each other's. It is a field command: last write wins (AD-12). A
// label to add must be one of the project's; one to remove that is not on
// the issue changes nothing.
type ChangeLabels struct {
	orgCmd
	IssueID string   `json:"issueId"`
	Add     []string `json:"add,omitempty"`
	Remove  []string `json:"remove,omitempty"`
}

func (c *ChangeLabels) Action() string        { return CmdChangeLabels }
func (c *ChangeLabels) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func changeLabels(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *ChangeLabels) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	switch {
	case len(c.Add) == 0 && len(c.Remove) == 0:
		return nil, invalid("labels", "give labels to add or remove")
	case len(c.Add) > MaxLabelChange || len(c.Remove) > MaxLabelChange:
		return nil, invalid("labels", "add or remove at most %d labels at once", MaxLabelChange)
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	labels, err := p.Labels(ctx, i.ProjectID)
	if err != nil {
		return nil, err
	}
	has := map[string]bool{}
	for _, id := range i.LabelIDs {
		has[id] = true
	}
	var remove []string
	removing := map[string]bool{}
	for _, ref := range c.Remove {
		id := ref
		if l, ok := namedLabel(labels, ref); ok {
			id = l.ID
		}
		// A label not on the issue (deleted meanwhile, or never there) is
		// already gone.
		if has[id] && !removing[id] {
			remove = append(remove, id)
			removing[id] = true
		}
	}
	var add []string
	adding := map[string]bool{}
	for _, ref := range c.Add {
		l, ok := namedLabel(labels, ref)
		if !ok {
			return nil, unknownLabel(labels, ref)
		}
		if removing[l.ID] {
			return nil, invalid("labels", "label %q is both added and removed", l.Name)
		}
		if !has[l.ID] && !adding[l.ID] {
			add = append(add, l.ID)
			adding[l.ID] = true
		}
	}
	if len(add) == 0 && len(remove) == 0 {
		return issueResult{i.ID}, nil
	}
	if err := p.SetLabels(ctx, i.ID, add, remove); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// namedLabel is the project label with the id or name ref (sameName).
func namedLabel(labels []Label, ref string) (Label, bool) {
	for _, l := range labels {
		if l.ID == ref {
			return l, true
		}
	}
	for _, l := range labels {
		if sameName(l.Name, ref) {
			return l, true
		}
	}
	return Label{}, false
}

func unknownLabel(labels []Label, ref string) error {
	valid := make([]string, len(labels))
	for k, l := range labels {
		valid[k] = l.Name
	}
	return invalid("label", "label %q is not one of this project's", ref).
		WithDetails(map[string]any{"reason": "label", "valid": valid})
}

// ---- issues.SetDueDate ------------------------------------------------------

// SetDueDate sets an issue's due date, a calendar date YYYY-MM-DD with no
// time or zone, or clears it with "" (BEN-42). It is a field command: last
// write wins (AD-12).
type SetDueDate struct {
	orgCmd
	IssueID string `json:"issueId"`
	DueDate string `json:"dueDate"`
}

func (c *SetDueDate) Action() string        { return CmdSetDueDate }
func (c *SetDueDate) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setDueDate(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetDueDate) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	date := strings.TrimSpace(c.DueDate)
	if date != "" && !ValidDate(date) {
		return nil, invalid("due_date", "dueDate %q is not a calendar date YYYY-MM-DD", c.DueDate)
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	if date == i.DueDate {
		return issueResult{i.ID}, nil
	}
	if err := p.SetDueDate(ctx, i.ID, date); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// ValidDate reports whether s is a real calendar date written YYYY-MM-DD.
func ValidDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Format(time.DateOnly) == s
}

// ---- issues.SetTitle --------------------------------------------------------

// SetTitle is a field command: last write wins (AD-12).
type SetTitle struct {
	orgCmd
	IssueID string `json:"issueId"`
	Title   string `json:"title"`
}

func (c *SetTitle) Action() string        { return CmdSetTitle }
func (c *SetTitle) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setTitle(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetTitle) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	title, err := cleanText(c.Title, MaxTitleLen, "title")
	if err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	if i.Title == title {
		return issueResult{i.ID}, nil
	}
	if err := p.SetTitle(ctx, i.ID, title); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// ---- issues.UpdateDescription -----------------------------------------------

// UpdateDescription replaces an issue's description, with a tree or with
// Markdown (which keeps the ids of unchanged blocks, AD-8). It is a strict
// content write with the kb.UpdatePageContent rules (AD-10, AD-12): the
// pipeline's revision check refuses an old BaseContentRevision with
// `stale_revision` carrying the latest contentRevision and content (as
// Markdown for a Markdown write), before the handler runs; the same tree
// again bumps nothing.
type UpdateDescription struct {
	orgCmd
	IssueID             string          `json:"issueId"`
	BaseContentRevision int64           `json:"baseContentRevision"`
	Content             json.RawMessage `json:"content,omitempty"`
	// Markdown is the description as Markdown, instead of Content.
	Markdown *string `json:"markdown,omitempty"`

	json preparedJSON
}

// Precompute validates a JSON description before the write transaction
// (BEN-7).
func (c *UpdateDescription) Precompute() {
	if c.Markdown == nil {
		c.json.prepare(c.Content)
	}
}

func (c *UpdateDescription) Action() string        { return CmdUpdateDescription }
func (c *UpdateDescription) Target() access.Target { return c.target(KindIssue, c.IssueID) }
func (c *UpdateDescription) ContentBase() (pipeline.ItemRef, int64) {
	return pipeline.ItemRef{Kind: KindIssue, ID: c.IssueID}, c.BaseContentRevision
}
func (c *UpdateDescription) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindIssue }

func updateDescription(ctx context.Context, tx pipeline.Tx, a access.Actor, c *UpdateDescription) (any, error) {
	var content json.RawMessage
	var err error
	switch {
	case c.Markdown != nil && !absent(c.Content):
		return nil, bothDescriptions()
	case c.Markdown == nil && absent(c.Content):
		return nil, invalid("content", "content is required")
	case c.Markdown == nil:
		if content, err = c.json.canonical(c.Content); err != nil {
			return nil, err
		}
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	stored, _, _, err := p.Description(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	var warnings []string
	if c.Markdown != nil {
		pr, err := liveProject(ctx, p, i.ProjectID)
		if err != nil {
			return nil, err
		}
		if content, err = fromMarkdown(ctx, p, a, c.OrgID, pr.WorkspaceID, i.ID, stored, *c.Markdown, &warnings); err != nil {
			return nil, err
		}
	}
	if bytes.Equal(stored, content) {
		return contentResult{i.ID, &c.ContentWrites, warnings}, nil
	}
	if err := checkFileRefs(ctx, p, a, c.OrgID, i.ID, stored, content); err != nil {
		return nil, err
	}
	if err := p.SetDescription(ctx, i.ID, content); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	c.Wrote(pipeline.ItemRef{Kind: KindIssue, ID: i.ID}, content)
	return contentResult{i.ID, &c.ContentWrites, warnings}, nil
}

// checkFileRefs refuses a description or comment tree that refers to a file
// the actor may not use (files.CheckRefs, AD-20); prev is the description
// before the write, nil for a new issue or comment.
func checkFileRefs(ctx context.Context, p Port, a access.Actor, orgID, issueID string, prev, next json.RawMessage) error {
	return files.CheckRefs(ctx, p, a, orgID, files.Item{Kind: files.KindIssue, ID: issueID}, prev, next)
}

// ---- issues.UpdateDescriptionSection ----------------------------------------

// StandardSections are the sections of an issue description in their
// standard order. A missing one written by UpdateDescriptionSection is placed
// before the first standard section that follows it.
var StandardSections = []string{"Problem", "Goal", "Steps to reproduce", "Expected behaviour", "Acceptance criteria",
	"Out of scope", "Agent notes", "Outcome"}

// DefaultCriteriaSection is the section CheckCriteria ticks in by default.
const DefaultCriteriaSection = "Acceptance criteria"

// UpdateDescriptionSection replaces one section of an issue's description
// (AD-31) with Markdown, as kb.UpdatePageSection does for a page: empty
// Markdown deletes it, otherwise it must start with a heading, and blocks
// outside it keep their ids and bytes. A section that is missing is added:
// before the first standard section (StandardSections) that follows it, else
// at the end. It is a strict content write on the whole description (AD-10,
// AD-12): a stale base is refused with the latest contentRevision and the
// section's Markdown.
type UpdateDescriptionSection struct {
	orgCmd
	IssueID             string `json:"issueId"`
	BaseContentRevision int64  `json:"baseContentRevision"`
	Section             string `json:"section"`
	Markdown            string `json:"markdown"`
}

func (c *UpdateDescriptionSection) Action() string        { return CmdUpdateDescriptionSection }
func (c *UpdateDescriptionSection) Target() access.Target { return c.target(KindIssue, c.IssueID) }
func (c *UpdateDescriptionSection) ContentBase() (pipeline.ItemRef, int64) {
	return pipeline.ItemRef{Kind: KindIssue, ID: c.IssueID}, c.BaseContentRevision
}
func (c *UpdateDescriptionSection) ChangesContent(item pipeline.ItemRef) bool {
	return item.Kind == KindIssue
}

func updateDescriptionSection(ctx context.Context, tx pipeline.Tx, a access.Actor, c *UpdateDescriptionSection) (any, error) {
	if strings.TrimSpace(c.Section) == "" {
		return nil, invalid("section", "section is required")
	}
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	pr, err := liveProject(ctx, p, i.ProjectID)
	if err != nil {
		return nil, err
	}
	stored, _, _, err := p.Description(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	if err := pipeline.RequirePreparation(ctx); err != nil {
		return nil, err
	}
	d, err := doc.ParseJSON(stored)
	if err != nil {
		return nil, err
	}
	r := &refs{ctx: ctx, p: p, actor: a, orgID: c.OrgID, workspaceID: pr.WorkspaceID, issue: i.ID}
	next, warnings, err := doc.ReplaceSection(ctx, d, c.Section, c.Markdown, r)
	var se *doc.SectionError
	// Only a missing section named by its heading text is added: a block id
	// or a path that names nothing is an error.
	ref := strings.TrimSpace(c.Section)
	byName := !doc.IsBlockID(strings.ToLower(ref)) && !strings.Contains(ref, ">")
	if errors.As(err, &se) && !se.Ambiguous && byName && strings.TrimSpace(c.Markdown) != "" {
		next, warnings, err = doc.InsertSection(ctx, d, standardPosition(d, c.Section), c.Markdown, r)
	}
	if r.err != nil {
		return nil, r.err
	}
	if err != nil {
		return nil, markdownError(err)
	}
	content, err := encodeDescription(next)
	if err != nil {
		return nil, err
	}
	return c.store(ctx, p, a, i.ID, stored, content, warnings)
}

// store writes a changed description; the same tree again bumps nothing.
func (c *orgCmd) store(ctx context.Context, p Port, a access.Actor, issueID string, stored, content json.RawMessage, warnings []string) (any, error) {
	if bytes.Equal(stored, content) {
		return contentResult{issueID, &c.ContentWrites, warnings}, nil
	}
	if err := checkFileRefs(ctx, p, a, c.OrgID, issueID, stored, content); err != nil {
		return nil, err
	}
	if err := p.SetDescription(ctx, issueID, content); err != nil {
		return nil, err
	}
	c.changed(KindIssue, issueID)
	c.Wrote(pipeline.ItemRef{Kind: KindIssue, ID: issueID}, content)
	return contentResult{issueID, &c.ContentWrites, warnings}, nil
}

// standardPosition is where a missing section named ref goes: before the
// first standard section after it that d has, else at the end.
func standardPosition(d *doc.Doc, ref string) doc.Position {
	name := strings.Join(strings.Fields(ref), " ")
	k := -1
	for j, s := range StandardSections {
		if strings.EqualFold(s, name) || strings.EqualFold(name, "Expected behavior") && s == "Expected behaviour" {
			k = j
		}
	}
	if k < 0 {
		return doc.Position{After: doc.End}
	}
	for _, next := range StandardSections[k+1:] {
		if s, _, err := doc.ResolveSection(d, next); err == nil {
			return doc.Position{Before: s.ID}
		}
	}
	return doc.Position{After: doc.End}
}

// ---- issues.CheckCriteria ---------------------------------------------------

// MaxCriteria caps the task items one CheckCriteria names.
const MaxCriteria = 100

// CheckCriteria ticks or unticks task items of an issue's description: by
// number among the task items of Section (default DefaultCriteriaSection, or
// the whole description when it has no such section), or by text. It names
// no base revision and the last write wins: an explicit AD-12 exception, a
// targeted toggle applied to the latest tree in the write transaction. Items
// already in the wanted state change nothing, and then nothing is bumped.
type CheckCriteria struct {
	orgCmd
	IssueID string        `json:"issueId"`
	Section string        `json:"section,omitempty"`
	Items   []doc.TaskRef `json:"items"`
	Checked bool          `json:"checked"`
}

func (c *CheckCriteria) Action() string                            { return CmdCheckCriteria }
func (c *CheckCriteria) Target() access.Target                     { return c.target(KindIssue, c.IssueID) }
func (c *CheckCriteria) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindIssue }

func checkCriteria(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CheckCriteria) (any, error) {
	if err := checkID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	switch {
	case len(c.Items) == 0:
		return nil, invalid("items", "name at least one item")
	case len(c.Items) > MaxCriteria:
		return nil, invalid("items", "at most %d items", MaxCriteria)
	}
	for _, it := range c.Items {
		if it.N < 0 || it.N == 0 && strings.TrimSpace(it.Text) == "" {
			return nil, invalid("items", "name each item by its number (from 1) or its text")
		}
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	stored, _, _, err := p.Description(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	d, err := doc.ParseJSON(stored)
	if err != nil {
		return nil, err
	}
	section := c.Section
	if strings.TrimSpace(section) == "" {
		section = DefaultCriteriaSection
		var se *doc.SectionError
		if _, _, err := doc.ResolveSection(d, section); errors.As(err, &se) && !se.Ambiguous {
			section = ""
		}
	}
	changed, err := doc.SetTaskItems(d, section, c.Items, c.Checked)
	if err != nil {
		return nil, markdownError(err)
	}
	if !changed {
		return contentResult{i.ID, &c.ContentWrites, nil}, nil
	}
	if err := doc.Validate(d); err != nil {
		return nil, err
	}
	content, err := encodeDescription(d)
	if err != nil {
		return nil, err
	}
	return c.store(ctx, p, a, i.ID, stored, content, nil)
}

// ---- revision steps ---------------------------------------------------------

// revisions are the pipeline's AD-10 steps for projects and issues.
type revisions struct{}

func (revisions) CheckContent(ctx context.Context, tx pipeline.Tx, cmd pipeline.Command, item pipeline.ItemRef, base int64) error {
	if item.Kind != KindIssue {
		return pipeline.Errorf(pipeline.CodeValidation, "%s has no content", item.Kind)
	}
	if err := checkID("issueId", item.ID); err != nil {
		return err
	}
	content, rev, ok, err := port(tx).Description(ctx, item.ID)
	if err != nil {
		return err
	}
	if !ok {
		return notFound(KindIssue)
	}
	if rev != base {
		// This write's tree is already the issue's (a retry whose first
		// answer was lost): not stale, and the handler then bumps nothing.
		// A Markdown write is never recognized this way: its base must match.
		if w, ok := cmd.(*UpdateDescriptionSection); ok {
			details, err := sectionDetails(content, rev, w.Section)
			if err != nil {
				return err
			}
			return pipeline.Errorf(pipeline.CodeStaleRevision, "issue description is at revision %d, not %d", rev, base).
				WithDetails(details)
		}
		u, isUpdate := cmd.(*UpdateDescription)
		if isUpdate && u.Markdown == nil && !absent(u.Content) {
			if mine, err := u.json.canonical(u.Content); err == nil && bytes.Equal(mine, content) {
				return nil
			}
		}
		details := map[string]any{"contentRevision": rev, "content": content}
		if isUpdate && u.Markdown != nil {
			md, err := toMarkdown(content)
			if err != nil {
				return err
			}
			details = map[string]any{"contentRevision": rev, "markdown": md}
		}
		return pipeline.Errorf(pipeline.CodeStaleRevision, "issue description is at revision %d, not %d", rev, base).
			WithDetails(details)
	}
	return nil
}

func (revisions) Bump(ctx context.Context, tx pipeline.Tx, item pipeline.ItemRef, content bool) error {
	return port(tx).Bump(ctx, item.Kind, item.ID, content && item.Kind == KindIssue, now())
}
