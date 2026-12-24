package issues

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Custom issue attributes (FR-49, AD-6). An Admin defines them at the
// org level or a workspace's (never per project); each applies to every
// project under its level. Values are field-level writes (AD-12), versioned
// like the built-in attributes (the snapshot's "custom" map, by attribute
// id). Definition commands change no issue: they bump nothing and write no
// activity.

const (
	CmdDefineAttribute     = "issues.DefineAttribute"
	CmdRenameAttribute     = "issues.RenameAttribute"
	CmdSetAttributeOptions = "issues.SetAttributeOptions"
	CmdDeleteAttribute     = "issues.DeleteAttribute"
	CmdSetAttribute        = "issues.SetAttribute"
)

// Attribute types.
const (
	AttrTypeText   = "text"
	AttrTypeNumber = "number"
	AttrTypeSelect = "select"
	AttrTypeDate   = "date"
	AttrTypeUser   = "user"
)

// AttributeTypes lists the attribute types.
var AttributeTypes = []string{AttrTypeText, AttrTypeNumber, AttrTypeSelect, AttrTypeDate, AttrTypeUser}

// Definition levels.
const (
	LevelOrg       = "org"
	LevelWorkspace = "workspace"
)

// Limits.
const (
	// MaxAttributes is the most custom attributes that apply to one project:
	// the org's and its workspace's together.
	MaxAttributes       = 20
	MaxAttributeNameLen = 30
	MaxOptions          = 50
	MaxOptionLen        = 30
	MaxTextValueLen     = 500
)

// AttrCustom is the snapshot key of an issue's custom values, by attribute id.
const AttrCustom = "custom"

func init() {
	// AD-4: definitions are an Admin action on their level; a value is an
	// Editor's field write on the issue.
	pipeline.Register(CmdDefineAttribute, access.RoleAdmin, defineAttribute)
	pipeline.Register(CmdRenameAttribute, access.RoleAdmin, renameAttribute)
	pipeline.Register(CmdSetAttributeOptions, access.RoleAdmin, setAttributeOptions)
	pipeline.Register(CmdDeleteAttribute, access.RoleAdmin, deleteAttribute)
	pipeline.Register(CmdSetAttribute, access.RoleEditor, setAttribute)
}

// AttributeDef is a custom attribute's definition. ScopeID is the org's id
// for an org attribute, else the workspace's.
type AttributeDef struct {
	ID        string    `json:"id"`
	Level     string    `json:"level"`
	ScopeID   string    `json:"scopeId"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Options   []string  `json:"options"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	// ScopeTrashed: a workspace attribute whose workspace is in the trash.
	// It applies to no live project, so it does not count toward the cap.
	ScopeTrashed bool `json:"-"`
}

// AttributePort is the storage of custom attributes and their values.
type AttributePort interface {
	// AttributeDefs lists every custom attribute definition of the org, in
	// creation order.
	AttributeDefs(ctx context.Context) ([]AttributeDef, error)
	// AttributeIDUsed reports whether any definition ever had the id.
	AttributeIDUsed(ctx context.Context, id string) (bool, error)
	InsertAttributeDef(ctx context.Context, d AttributeDef) error
	RenameAttributeDef(ctx context.Context, id, name string) error
	// SetAttributeDefOptions stores a select attribute's options and
	// deletes the values no longer among them.
	SetAttributeDefOptions(ctx context.Context, id string, options []string) error
	// DeleteAttributeDef deletes the definition and every value of it.
	DeleteAttributeDef(ctx context.Context, id string) error
	// SetIssueAttribute stores an issue's value of an attribute (nil
	// deletes it).
	SetIssueAttribute(ctx context.Context, issueID, attrID string, value json.RawMessage) error
}

// Applies reports whether the definition applies to the workspace's projects.
func (d AttributeDef) Applies(workspaceID string) bool {
	return d.Level == LevelOrg || d.ScopeID == workspaceID
}

// Applicable is the definitions that apply to a workspace's projects: the
// org's first, then the workspace's, each in creation order.
func Applicable(defs []AttributeDef, workspaceID string) []AttributeDef {
	out := []AttributeDef{}
	for _, lvl := range []string{LevelOrg, LevelWorkspace} {
		for _, d := range defs {
			if d.Level == lvl && d.Applies(workspaceID) {
				out = append(out, d)
			}
		}
	}
	return out
}

// applying is how many attributes apply, at most, to a project under the level:
// for the org, its own plus the most any workspace has; for a workspace, the
// org's plus its own.
func applying(defs []AttributeDef, level, scopeID string) int {
	org, per := 0, map[string]int{}
	for _, d := range defs {
		switch {
		case d.Level == LevelOrg:
			org++
		case !d.ScopeTrashed:
			per[d.ScopeID]++
		}
	}
	if level == LevelWorkspace {
		return org + per[scopeID]
	}
	most := 0
	for _, n := range per {
		most = max(most, n)
	}
	return org + most
}

// defCmd is a definition command: it targets the org, or the workspace
// when WorkspaceID is given, and changes no item.
type defCmd struct {
	orgCmd
	WorkspaceID string `json:"workspaceId,omitempty"`
	AttributeID string `json:"attributeId"`
}

func (c *defCmd) Target() access.Target {
	if c.WorkspaceID != "" {
		return c.target("workspace", c.WorkspaceID)
	}
	return c.target("org", c.OrgID)
}
func (c *defCmd) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (c *defCmd) MutatesItem() bool               { return false }

func (c *defCmd) level() (string, string) {
	if c.WorkspaceID != "" {
		return LevelWorkspace, c.WorkspaceID
	}
	return LevelOrg, c.OrgID
}

// start checks the ids and the level's workspace, and reads every
// definition of the org.
func (c *defCmd) start(ctx context.Context, tx pipeline.Tx) (AttributePort, []AttributeDef, error) {
	if err := shared.CheckID("attributeId", c.AttributeID); err != nil {
		return nil, nil, err
	}
	p := port(tx)
	if c.WorkspaceID != "" {
		if err := shared.CheckID("workspaceId", c.WorkspaceID); err != nil {
			return nil, nil, err
		}
		if live, err := p.WorkspaceLive(ctx, c.WorkspaceID); err != nil {
			return nil, nil, err
		} else if !live {
			return nil, nil, shared.NotFound("workspace")
		}
	}
	defs, err := p.AttributeDefs(ctx)
	return p, defs, err
}

// own is the command's attribute, which must be of its level: one of
// another level is not found.
func (c *defCmd) own(defs []AttributeDef) (AttributeDef, error) {
	level, scope := c.level()
	for _, d := range defs {
		if d.ID == c.AttributeID && d.Level == level && d.ScopeID == scope {
			return d, nil
		}
	}
	return AttributeDef{}, shared.NotFound("attribute")
}

// attributeName cleans a name and refuses one that another attribute
// applying to the same projects already has, case and spacing ignored.
func attributeName(defs []AttributeDef, level, scope, name, except string) (string, error) {
	n, err := cleanText(name, MaxAttributeNameLen, "name")
	if err != nil {
		return "", err
	}
	for _, d := range defs {
		if d.ID == except || !sameName(d.Name, n) {
			continue
		}
		// An org attribute meets every workspace's; a workspace's meets the
		// org's and its own.
		if level == LevelOrg || d.Level == LevelOrg || d.ScopeID == scope {
			return "", shared.Invalid("name_taken", "an attribute named %q already applies here", d.Name)
		}
	}
	return n, nil
}

// cleanOptions checks a select attribute's options: 1 to MaxOptions names
// of 1 to MaxOptionLen characters, distinct case ignored.
func cleanOptions(opts []string) ([]string, error) {
	if len(opts) == 0 || len(opts) > MaxOptions {
		return nil, shared.Invalid("options", "a select attribute needs 1 to %d options", MaxOptions)
	}
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		n, err := cleanText(o, MaxOptionLen, "option")
		if err != nil {
			return nil, shared.Invalid("options", "options need 1 to %d characters", MaxOptionLen)
		}
		for _, x := range out {
			if sameName(x, n) {
				return nil, shared.Invalid("options", "the option %q is listed twice", n)
			}
		}
		out = append(out, n)
	}
	return out, nil
}

// defResult is a definition command's result: the definition as stored.
type defResult struct{ id string }

func (r defResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	defs, err := port(tx).AttributeDefs(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range defs {
		if d.ID == r.id {
			return d, nil
		}
	}
	return nil, shared.NotFound("attribute")
}

// ---- issues.DefineAttribute -------------------------------------------------

// DefineAttribute adds a custom attribute at the org level, or a
// workspace's when WorkspaceID is given. It is idempotent by AttributeID.
type DefineAttribute struct {
	defCmd
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
}

func (c *DefineAttribute) Action() string { return CmdDefineAttribute }

func defineAttribute(ctx context.Context, tx pipeline.Tx, a access.Actor, c *DefineAttribute) (any, error) {
	p, defs, err := c.start(ctx, tx)
	if err != nil {
		return nil, err
	}
	level, scope := c.level()
	if old, err := c.own(defs); err == nil && old.Type == c.Type && sameName(old.Name, c.Name) {
		return defResult{old.ID}, nil
	}
	if slices.ContainsFunc(defs, func(d AttributeDef) bool { return d.ID == c.AttributeID }) {
		return nil, shared.IDTaken()
	}
	if used, err := p.AttributeIDUsed(ctx, c.AttributeID); err != nil {
		return nil, err
	} else if used {
		return nil, shared.IDTaken()
	}
	if !slices.Contains(AttributeTypes, c.Type) {
		return nil, shared.Invalid("attribute_type", "type must be text, number, select, date or user").
			WithDetails(map[string]any{"reason": "attribute_type", "valid": AttributeTypes})
	}
	name, err := attributeName(defs, level, scope, c.Name, "")
	if err != nil {
		return nil, err
	}
	opts := []string{}
	switch {
	case c.Type == AttrTypeSelect:
		if opts, err = cleanOptions(c.Options); err != nil {
			return nil, err
		}
	case len(c.Options) > 0:
		return nil, shared.Invalid("options", "only a select attribute has options")
	}
	if applying(defs, level, scope) >= MaxAttributes {
		return nil, shared.Conflict("limit", "at most %d custom attributes apply to a project", MaxAttributes)
	}
	d := AttributeDef{ID: c.AttributeID, Level: level, ScopeID: scope, Name: name, Type: c.Type, Options: opts,
		CreatedBy: a.UserID, CreatedAt: now()}
	if err := p.InsertAttributeDef(ctx, d); err != nil {
		return nil, err
	}
	return defResult{d.ID}, nil
}

// ---- issues.RenameAttribute -------------------------------------------------

type RenameAttribute struct {
	defCmd
	Name string `json:"name"`
}

func (c *RenameAttribute) Action() string { return CmdRenameAttribute }

func renameAttribute(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RenameAttribute) (any, error) {
	p, defs, err := c.start(ctx, tx)
	if err != nil {
		return nil, err
	}
	d, err := c.own(defs)
	if err != nil {
		return nil, err
	}
	name, err := attributeName(defs, d.Level, d.ScopeID, c.Name, d.ID)
	if err != nil {
		return nil, err
	}
	if name != d.Name {
		if err := p.RenameAttributeDef(ctx, d.ID, name); err != nil {
			return nil, err
		}
	}
	return defResult{d.ID}, nil
}

// ---- issues.SetAttributeOptions ---------------------------------------------

// SetAttributeOptions replaces a select attribute's options. Issues holding
// an option no longer listed lose that value.
type SetAttributeOptions struct {
	defCmd
	Options []string `json:"options"`
}

func (c *SetAttributeOptions) Action() string { return CmdSetAttributeOptions }

func setAttributeOptions(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetAttributeOptions) (any, error) {
	p, defs, err := c.start(ctx, tx)
	if err != nil {
		return nil, err
	}
	d, err := c.own(defs)
	if err != nil {
		return nil, err
	}
	if d.Type != AttrTypeSelect {
		return nil, shared.Invalid("options", "only a select attribute has options")
	}
	opts, err := cleanOptions(c.Options)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(opts, d.Options) {
		if err := p.SetAttributeDefOptions(ctx, d.ID, opts); err != nil {
			return nil, err
		}
	}
	return defResult{d.ID}, nil
}

// ---- issues.DeleteAttribute -------------------------------------------------

// DeleteAttribute deletes a custom attribute and its value on every issue.
type DeleteAttribute struct {
	defCmd
}

func (c *DeleteAttribute) Action() string { return CmdDeleteAttribute }

// AttributeDeleted is issues.DeleteAttribute's result.
type AttributeDeleted struct {
	ID string `json:"id"`
}

func deleteAttribute(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *DeleteAttribute) (any, error) {
	p, defs, err := c.start(ctx, tx)
	if err != nil {
		return nil, err
	}
	d, err := c.own(defs)
	if err != nil {
		return nil, err
	}
	if err := p.DeleteAttributeDef(ctx, d.ID); err != nil {
		return nil, err
	}
	return AttributeDeleted{ID: d.ID}, nil
}
