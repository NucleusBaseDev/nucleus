package issues

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// A project's catalog (FR-44, FR-45): its statuses, issue
// types and labels, managed by the project's admins. Each change bumps the
// project's revision and writes one activity row about the project.

// Catalog kinds (the Port's kind argument).
const (
	CatalogStatus = "status"
	CatalogType   = "type"
	CatalogLabel  = "label"
)

// MaxCatalogNameLen caps a status, type or label name, in characters.
const MaxCatalogNameLen = 30

// LabelColors are the eight DESIGN.md colours a label may take.
var LabelColors = []string{"jade", "amber", "violet", "sky", "rose", "moss", "slate", "red"}

// Label is one of a project's labels.
type Label struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Color     string `json:"color"`
}

const (
	CmdCreateStatus    = "issues.CreateStatus"
	CmdRenameStatus    = "issues.RenameStatus"
	CmdReorderStatuses = "issues.ReorderStatuses"
	CmdDeleteStatus    = "issues.DeleteStatus"
	// CmdSetStatusWaits turns a status's Status.WaitsForPerson on or off.
	CmdSetStatusWaits = "issues.SetStatusWaits"
	CmdCreateType     = "issues.CreateType"
	CmdRenameType     = "issues.RenameType"
	CmdReorderTypes   = "issues.ReorderTypes"
	CmdDeleteType     = "issues.DeleteType"
	CmdCreateLabel    = "issues.CreateLabel"
	CmdRenameLabel    = "issues.RenameLabel"
	CmdDeleteLabel    = "issues.DeleteLabel"
)

func init() {
	pipeline.Register(CmdCreateStatus, access.RoleAdmin, createStatus)
	pipeline.Register(CmdRenameStatus, access.RoleAdmin, renameCatalog[*RenameStatus])
	pipeline.Register(CmdReorderStatuses, access.RoleAdmin, reorderCatalog[*ReorderStatuses])
	pipeline.Register(CmdDeleteStatus, access.RoleAdmin, deleteCatalog[*DeleteStatus])
	pipeline.Register(CmdSetStatusWaits, access.RoleAdmin, setStatusWaits)
	pipeline.Register(CmdCreateType, access.RoleAdmin, createType)
	pipeline.Register(CmdRenameType, access.RoleAdmin, renameCatalog[*RenameType])
	pipeline.Register(CmdReorderTypes, access.RoleAdmin, reorderCatalog[*ReorderTypes])
	pipeline.Register(CmdDeleteType, access.RoleAdmin, deleteCatalog[*DeleteType])
	pipeline.Register(CmdCreateLabel, access.RoleAdmin, createLabel)
	pipeline.Register(CmdRenameLabel, access.RoleAdmin, renameCatalog[*RenameLabel])
	pipeline.Register(CmdDeleteLabel, access.RoleAdmin, deleteCatalog[*DeleteLabel])
}

// CatalogLists reads a live project's statuses, types and labels.
type CatalogLists interface {
	Statuses(ctx context.Context, projectID string) ([]Status, error)
	Types(ctx context.Context, projectID string) ([]IssueType, error)
	// Labels lists the project's labels by name.
	Labels(ctx context.Context, projectID string) ([]Label, error)
}

// CatalogPort is the storage of project catalogs.
type CatalogPort interface {
	CatalogLists
	InsertStatus(ctx context.Context, s Status) error
	InsertType(ctx context.Context, t IssueType) error
	InsertLabel(ctx context.Context, l Label, by string, at time.Time) error
	// CatalogIDUsed reports whether any status, type or label row (by kind)
	// has the id, in any project.
	CatalogIDUsed(ctx context.Context, kind, id string) (bool, error)
	RenameCatalog(ctx context.Context, kind, id, name string) error
	// SetCatalogOrder stores the order of the given status or type ids.
	SetCatalogOrder(ctx context.Context, kind string, ids []string) error
	// CatalogUseCount counts the issues, trashed ones included, using the
	// status or type.
	CatalogUseCount(ctx context.Context, kind, id string) (int, error)
	DeleteCatalog(ctx context.Context, kind, id string) error
}

// projectCmd is a catalog command: it targets and changes one project.
type projectCmd struct {
	orgCmd
	ProjectID string `json:"projectId"`
}

func (c *projectCmd) Target() access.Target { return c.target(KindProject, c.ProjectID) }
func (c *projectCmd) project() *projectCmd  { return c }

// entry is one row of a catalog list, whatever its kind.
type entry struct{ id, name string }

// catalog reads the project's list of the kind, in order.
func catalog(ctx context.Context, p CatalogLists, kind, projectID string) ([]entry, error) {
	var out []entry
	switch kind {
	case CatalogStatus:
		st, err := p.Statuses(ctx, projectID)
		for _, s := range st {
			out = append(out, entry{s.ID, s.Name})
		}
		return out, err
	case CatalogType:
		ty, err := p.Types(ctx, projectID)
		for _, t := range ty {
			out = append(out, entry{t.ID, t.Name})
		}
		return out, err
	}
	lb, err := p.Labels(ctx, projectID)
	for _, l := range lb {
		out = append(out, entry{l.ID, l.Name})
	}
	return out, err
}

// startCatalog checks the ids and reads the live project and its list.
func startCatalog(ctx context.Context, tx pipeline.Tx, c *projectCmd, kind string, ids ...string) (CatalogPort, []entry, error) {
	if err := shared.CheckID("projectId", c.ProjectID); err != nil {
		return nil, nil, err
	}
	for _, id := range ids {
		if err := shared.CheckID(kind+"Id", id); err != nil {
			return nil, nil, err
		}
	}
	p := port(tx)
	if _, err := liveProject(ctx, p, c.ProjectID); err != nil {
		return nil, nil, err
	}
	list, err := catalog(ctx, p, kind, c.ProjectID)
	return p, list, err
}

// catalogName cleans a name and refuses one the list already has (another
// entry than except), case and spacing ignored.
func catalogName(list []entry, kind, name, except string) (string, error) {
	n, err := cleanText(name, MaxCatalogNameLen, "name")
	if err != nil {
		return "", err
	}
	for _, e := range list {
		if e.id != except && sameName(e.name, n) {
			return "", shared.Invalid("name_taken", "the project already has a %s named %q", kind, e.name)
		}
	}
	return n, nil
}

func find(list []entry, id string) (entry, bool) {
	for _, e := range list {
		if e.id == id {
			return e, true
		}
	}
	return entry{}, false
}

// created checks a create's id: an entry of this project with it means the
// create already ran (AD-13); another row with it is `conflict` id_taken.
func created(ctx context.Context, p CatalogPort, list []entry, kind, id string) (bool, error) {
	if _, ok := find(list, id); ok {
		return true, nil
	}
	used, err := p.CatalogIDUsed(ctx, kind, id)
	if err != nil {
		return false, err
	}
	if used {
		return false, shared.IDTaken()
	}
	return false, nil
}

// finish bumps the project and returns it with its catalog.
func (c *projectCmd) finish() (any, error) {
	c.changed(KindProject, c.ProjectID)
	return projectResult{c.ProjectID}, nil
}

// appendRank orders the list with id last and rewrites the stored ranks.
func appendRank(ctx context.Context, p CatalogPort, kind string, list []entry, id string) error {
	ids := make([]string, 0, len(list)+1)
	for _, e := range list {
		ids = append(ids, e.id)
	}
	return p.SetCatalogOrder(ctx, kind, append(ids, id))
}

// ---- create -----------------------------------------------------------------

// CreateStatus adds a status at the end of the project's order.
type CreateStatus struct {
	projectCmd
	StatusID string `json:"statusId"`
	Name     string `json:"name"`
	Category string `json:"category"`
}

func (c *CreateStatus) Action() string { return CmdCreateStatus }

func createStatus(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *CreateStatus) (any, error) {
	p, list, err := startCatalog(ctx, tx, &c.projectCmd, CatalogStatus, c.StatusID)
	if err != nil {
		return nil, err
	}
	if done, err := created(ctx, p, list, CatalogStatus, c.StatusID); err != nil || done {
		return projectResult{c.ProjectID}, err
	}
	if !slices.Contains(Categories, c.Category) {
		return nil, shared.Invalid("category", "category must be one of %s", strings.Join(Categories, ", ")).
			WithDetails(map[string]any{"reason": "category", "valid": Categories})
	}
	name, err := catalogName(list, CatalogStatus, c.Name, "")
	if err != nil {
		return nil, err
	}
	if err := p.InsertStatus(ctx, Status{ID: c.StatusID, ProjectID: c.ProjectID, Name: name, Category: c.Category, Rank: rankKey(len(list))}); err != nil {
		return nil, err
	}
	if err := appendRank(ctx, p, CatalogStatus, list, c.StatusID); err != nil {
		return nil, err
	}
	return c.finish()
}

// CreateType adds an issue type at the end of the project's order.
type CreateType struct {
	projectCmd
	TypeID string `json:"typeId"`
	Name   string `json:"name"`
}

func (c *CreateType) Action() string { return CmdCreateType }

func createType(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *CreateType) (any, error) {
	p, list, err := startCatalog(ctx, tx, &c.projectCmd, CatalogType, c.TypeID)
	if err != nil {
		return nil, err
	}
	if done, err := created(ctx, p, list, CatalogType, c.TypeID); err != nil || done {
		return projectResult{c.ProjectID}, err
	}
	name, err := catalogName(list, CatalogType, c.Name, "")
	if err != nil {
		return nil, err
	}
	if err := p.InsertType(ctx, IssueType{ID: c.TypeID, ProjectID: c.ProjectID, Name: name, Rank: rankKey(len(list))}); err != nil {
		return nil, err
	}
	if err := appendRank(ctx, p, CatalogType, list, c.TypeID); err != nil {
		return nil, err
	}
	return c.finish()
}

// CreateLabel adds a label with one of LabelColors.
type CreateLabel struct {
	projectCmd
	LabelID string `json:"labelId"`
	Name    string `json:"name"`
	Color   string `json:"color"`
}

func (c *CreateLabel) Action() string { return CmdCreateLabel }

func createLabel(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateLabel) (any, error) {
	p, list, err := startCatalog(ctx, tx, &c.projectCmd, CatalogLabel, c.LabelID)
	if err != nil {
		return nil, err
	}
	if done, err := created(ctx, p, list, CatalogLabel, c.LabelID); err != nil || done {
		return projectResult{c.ProjectID}, err
	}
	if !slices.Contains(LabelColors, c.Color) {
		return nil, shared.Invalid("color", "color must be one of %s", strings.Join(LabelColors, ", ")).
			WithDetails(map[string]any{"reason": "color", "valid": LabelColors})
	}
	name, err := catalogName(list, CatalogLabel, c.Name, "")
	if err != nil {
		return nil, err
	}
	if err := p.InsertLabel(ctx, Label{ID: c.LabelID, ProjectID: c.ProjectID, Name: name, Color: c.Color}, a.UserID, now()); err != nil {
		return nil, err
	}
	return c.finish()
}

// ---- rename, reorder, delete ------------------------------------------------

// catalogCmd is what rename, reorder and delete need of a command.
type catalogCmd interface {
	pipeline.Command
	project() *projectCmd
	kind() string
}

// RenameStatus, RenameType and RenameLabel rename one entry.
type RenameStatus struct {
	projectCmd
	StatusID string `json:"statusId"`
	Name     string `json:"name"`
}
type RenameType struct {
	projectCmd
	TypeID string `json:"typeId"`
	Name   string `json:"name"`
}
type RenameLabel struct {
	projectCmd
	LabelID string `json:"labelId"`
	Name    string `json:"name"`
}

func (c *RenameStatus) Action() string { return CmdRenameStatus }
func (c *RenameType) Action() string   { return CmdRenameType }
func (c *RenameLabel) Action() string  { return CmdRenameLabel }
func (c *RenameStatus) kind() string   { return CatalogStatus }
func (c *RenameType) kind() string     { return CatalogType }
func (c *RenameLabel) kind() string    { return CatalogLabel }

type renamer interface {
	catalogCmd
	renaming() (id, name string)
}

func (c *RenameStatus) renaming() (string, string) { return c.StatusID, c.Name }
func (c *RenameType) renaming() (string, string)   { return c.TypeID, c.Name }
func (c *RenameLabel) renaming() (string, string)  { return c.LabelID, c.Name }

func renameCatalog[C renamer](ctx context.Context, tx pipeline.Tx, _ access.Actor, c C) (any, error) {
	id, raw := c.renaming()
	p, list, err := startCatalog(ctx, tx, c.project(), c.kind(), id)
	if err != nil {
		return nil, err
	}
	e, ok := find(list, id)
	if !ok {
		return nil, shared.NotFound(c.kind())
	}
	name, err := catalogName(list, c.kind(), raw, id)
	if err != nil {
		return nil, err
	}
	if name == e.name {
		return projectResult{c.project().ProjectID}, nil
	}
	if err := p.RenameCatalog(ctx, c.kind(), id, name); err != nil {
		return nil, err
	}
	return c.project().finish()
}

// ReorderStatuses and ReorderTypes set the whole order: every id of the
// project's list, once.
type ReorderStatuses struct {
	projectCmd
	StatusIDs []string `json:"statusIds"`
}
type ReorderTypes struct {
	projectCmd
	TypeIDs []string `json:"typeIds"`
}

func (c *ReorderStatuses) Action() string { return CmdReorderStatuses }
func (c *ReorderTypes) Action() string    { return CmdReorderTypes }
func (c *ReorderStatuses) kind() string   { return CatalogStatus }
func (c *ReorderTypes) kind() string      { return CatalogType }

type reorderer interface {
	catalogCmd
	order() []string
}

func (c *ReorderStatuses) order() []string { return c.StatusIDs }
func (c *ReorderTypes) order() []string    { return c.TypeIDs }

func reorderCatalog[C reorderer](ctx context.Context, tx pipeline.Tx, _ access.Actor, c C) (any, error) {
	p, list, err := startCatalog(ctx, tx, c.project(), c.kind())
	if err != nil {
		return nil, err
	}
	ids := c.order()
	same := len(ids) == len(list)
	seen := map[string]bool{}
	for _, id := range ids {
		if _, ok := find(list, id); !ok || seen[id] {
			same = false
		}
		seen[id] = true
	}
	if !same {
		return nil, shared.Invalid("order", "give every %s id of the project once", c.kind())
	}
	if slices.EqualFunc(ids, list, func(id string, e entry) bool { return id == e.id }) {
		return projectResult{c.project().ProjectID}, nil
	}
	if err := p.SetCatalogOrder(ctx, c.kind(), ids); err != nil {
		return nil, err
	}
	return c.project().finish()
}

// DeleteStatus and DeleteType are refused while any issue (trashed ones
// included, so a restore never finds its status gone) uses the entry, and
// for a project's last status, last done-category status or last type.
// DeleteLabel removes the label from every issue that carries it.
type DeleteStatus struct {
	projectCmd
	StatusID string `json:"statusId"`
}
type DeleteType struct {
	projectCmd
	TypeID string `json:"typeId"`
}
type DeleteLabel struct {
	projectCmd
	LabelID string `json:"labelId"`
}

func (c *DeleteStatus) Action() string { return CmdDeleteStatus }
func (c *DeleteType) Action() string   { return CmdDeleteType }
func (c *DeleteLabel) Action() string  { return CmdDeleteLabel }
func (c *DeleteStatus) kind() string   { return CatalogStatus }
func (c *DeleteType) kind() string     { return CatalogType }
func (c *DeleteLabel) kind() string    { return CatalogLabel }

type deleter interface {
	catalogCmd
	deleting() string
}

func (c *DeleteStatus) deleting() string { return c.StatusID }
func (c *DeleteType) deleting() string   { return c.TypeID }
func (c *DeleteLabel) deleting() string  { return c.LabelID }

func deleteCatalog[C deleter](ctx context.Context, tx pipeline.Tx, _ access.Actor, c C) (any, error) {
	id, kind := c.deleting(), c.kind()
	p, list, err := startCatalog(ctx, tx, c.project(), kind, id)
	if err != nil {
		return nil, err
	}
	if _, ok := find(list, id); !ok {
		return nil, shared.NotFound(kind)
	}
	if kind != CatalogLabel {
		if len(list) == 1 {
			return nil, shared.Conflict("last", "a project keeps at least one %s", kind)
		}
		if kind == CatalogStatus {
			if err := lastDone(ctx, p, c.project().ProjectID, id); err != nil {
				return nil, err
			}
		}
		n, err := p.CatalogUseCount(ctx, kind, id)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, pipeline.Errorf(pipeline.CodeConflict, "%d issues use this %s: move them to another %s first", n, kind, kind).
				WithDetails(map[string]any{"reason": "in_use", "issues": n})
		}
	}
	if err := p.DeleteCatalog(ctx, kind, id); err != nil {
		return nil, err
	}
	return c.project().finish()
}

// lastDone refuses deleting the project's only done-category status: an
// issue could then never be closed.
func lastDone(ctx context.Context, p CatalogLists, projectID, id string) error {
	st, err := p.Statuses(ctx, projectID)
	if err != nil {
		return err
	}
	done := 0
	isDone := false
	for _, s := range st {
		if s.Category == CategoryDone {
			done++
			isDone = isDone || s.ID == id
		}
	}
	if isDone && done == 1 {
		return shared.Conflict("last_done", "a project keeps at least one done status")
	}
	return nil
}
