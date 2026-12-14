package settings

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The settings cascade (AD-6, FR-17..FR-19): each key resolves instance >
// organization > workspace > project. The highest lock wins; otherwise the
// nearest level that sets the key; otherwise the registry default. No other
// code reads setting rows: they arrive here through the store's ports.

// Level is one level of the cascade.
type Level string

const (
	LevelInstance  Level = "instance"
	LevelOrg       Level = "org"
	LevelWorkspace Level = "workspace"
	LevelProject   Level = "project"
)

// Levels lists the cascade from the top.
var Levels = []Level{LevelInstance, LevelOrg, LevelWorkspace, LevelProject}

func (l Level) depth() int { return slices.Index(Levels, l) }

// Valid reports whether l is a cascade level.
func (l Level) Valid() bool { return l.depth() >= 0 }

// Def declares one cascading key (AD-6 registry).
type Def struct {
	Key string
	// Type names the value's shape for clients: "bool", "megabytes", "days", "status_template"
	// or "type_template".
	Type string
	// Levels are where the key may be set.
	Levels  []Level
	Default json.RawMessage
	// ReadOnly exposes the registry value as an instance policy.
	ReadOnly bool
	// Normalize validates a value and returns its canonical JSON.
	Normalize func(json.RawMessage) (json.RawMessage, error)
}

var registry []Def

// Register declares a key. Keys are listed in registration order.
func Register(d Def) {
	if _, ok := Lookup(d.Key); ok {
		panic("settings: key " + d.Key + " registered twice")
	}
	registry = append(registry, d)
}

// Lookup returns a key's declaration.
func Lookup(key string) (Def, bool) {
	for _, d := range registry {
		if d.Key == key {
			return d, true
		}
	}
	return Def{}, false
}

// Defs lists every declared key.
func Defs() []Def { return slices.Clone(registry) }

// Scope is the place a setting is resolved at: the instance (all empty), an
// organization, a workspace or a project.
type Scope struct {
	OrgID       string
	WorkspaceID string
	ProjectID   string
}

// Level is the scope's own level.
func (s Scope) Level() Level {
	switch {
	case s.ProjectID != "":
		return LevelProject
	case s.WorkspaceID != "":
		return LevelWorkspace
	case s.OrgID != "":
		return LevelOrg
	}
	return LevelInstance
}

// ID is the scope's id at level l ("" for the instance).
func (s Scope) ID(l Level) string {
	switch l {
	case LevelOrg:
		return s.OrgID
	case LevelWorkspace:
		return s.WorkspaceID
	case LevelProject:
		return s.ProjectID
	}
	return ""
}

// Target is what changing settings at the scope is authorized against.
func (s Scope) Target() access.Target {
	switch s.Level() {
	case LevelProject:
		return access.Target{Kind: "project", ID: s.ProjectID, OrgID: s.OrgID}
	case LevelWorkspace:
		return access.Target{Kind: "workspace", ID: s.WorkspaceID, OrgID: s.OrgID}
	case LevelOrg:
		return access.Target{Kind: "org", ID: s.OrgID, OrgID: s.OrgID}
	}
	return access.Target{Kind: "instance"}
}

// Row is one stored setting at one level.
type Row struct {
	Level     Level
	ScopeID   string
	Key       string
	Value     json.RawMessage
	Locked    bool
	UpdatedBy string
	UpdatedAt time.Time
}

// State is how a setting's effective value comes to a level (FR-19).
type State string

const (
	// StateInherited: the level leaves the key unset; Source is the
	// ancestor that sets it, or "default".
	StateInherited State = "inherited"
	// StateOverridden: the level sets the key itself.
	StateOverridden State = "overridden"
	// StateLocked: a level above locked the key; this level cannot set it.
	StateLocked State = "locked"
)

// SourceDefault is the Source of a registry default.
const SourceDefault = "default"

// Effective is a key's resolved value at one level, with its provenance.
type Effective struct {
	Key   string          `json:"key"`
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
	State State           `json:"state"`
	// Source is the level the value comes from, or "default".
	Source string `json:"source"`
	// Locked is true when this level locks the key for the levels below.
	Locked bool `json:"locked"`
	// Settable is true when the key is declared at this level.
	Settable bool `json:"settable"`
	// Levels are where the key may be set.
	Levels []Level `json:"levels"`
	// Inherited is the value this level would have without its own row
	// (what "revert to inherited" restores), and its source.
	Inherited       json.RawMessage `json:"inherited"`
	InheritedSource string          `json:"inheritedSource"`
}

// Resolve resolves def at level at from the rows along one chain (rows of
// other keys, of undeclared levels and below at are ignored).
func Resolve(def Def, rows []Row, at Level) Effective {
	byLevel := map[Level]Row{}
	for _, r := range rows {
		if !def.ReadOnly && r.Key == def.Key && slices.Contains(def.Levels, r.Level) && r.Level.depth() <= at.depth() {
			byLevel[r.Level] = r
		}
	}
	e := Effective{
		Key: def.Key, Type: def.Type, Settable: !def.ReadOnly && slices.Contains(def.Levels, at), Levels: def.Levels,
		Value: def.Default, State: StateInherited, Source: SourceDefault,
		Inherited: def.Default, InheritedSource: SourceDefault,
	}
	// A logo identifies only its owner. No ancestor logo or lock crosses levels.
	if def.Key == KeyLogo {
		if at == LevelProject && !projectLogosAllowed(rows) {
			e.Settable = false
			return e
		}
		if r, ok := byLevel[at]; ok {
			e.Value, e.Source, e.State = r.Value, string(at), StateOverridden
		}
		return e
	}
	for _, l := range Levels[:at.depth()] {
		if r, ok := byLevel[l]; ok {
			e.Inherited, e.InheritedSource = r.Value, string(l)
			if r.Locked {
				e.Value, e.Source, e.State = r.Value, string(l), StateLocked
				return e
			}
		}
	}
	e.Value, e.Source = e.Inherited, e.InheritedSource
	if r, ok := byLevel[at]; ok {
		e.Value, e.Source, e.State, e.Locked = r.Value, string(at), StateOverridden, r.Locked
	}
	return e
}

// lockedAbove returns the level above at that locks def, if any.
func lockedAbove(def Def, rows []Row, at Level) (Level, bool) {
	e := Resolve(def, rows, at)
	if e.State == StateLocked {
		return Level(e.Source), true
	}
	return "", false
}

// ---- reads ------------------------------------------------------------------

// CascadeStore reads the rows along a scope's chain. It fills the scope's
// missing ancestors (a project's workspace) and reports found false when a
// container of the scope does not exist or is trashed.
type CascadeStore interface {
	Chain(ctx context.Context, at Scope) (rows []Row, full Scope, found bool, err error)
}

// CascadeReader serves resolved settings to adapters.
type CascadeReader struct{ store CascadeStore }

// NewCascadeReader returns a reader over s.
func NewCascadeReader(s CascadeStore) *CascadeReader { return &CascadeReader{store: s} }

// Resolve returns key's effective value at a scope, without an access
// check: for server code such as actor building.
func (r *CascadeReader) Resolve(ctx context.Context, key string, at Scope) (Effective, error) {
	def, ok := Lookup(key)
	if !ok {
		return Effective{}, pipeline.Errorf(pipeline.CodeValidation, "unknown setting %q", key)
	}
	rows, full, found, err := r.store.Chain(ctx, at)
	if err != nil {
		return Effective{}, err
	}
	if !found {
		return Effective{}, pipeline.Errorf(pipeline.CodeNotFound, "%s not found", at.Level())
	}
	return Resolve(def, rows, full.Level()), nil
}

// Settings is every key that applies at a level, resolved, and whether the
// actor may change them.
type Settings struct {
	Level    Level       `json:"level"`
	ScopeID  string      `json:"scopeId,omitempty"`
	CanEdit  bool        `json:"canEdit"`
	Settings []Effective `json:"settings"`
}

// CanView reports whether the actor may read settings at the scope: root at
// the instance, a reader of the container elsewhere. Editors and read-only
// users see settings view-only (AD-4).
func CanView(a access.Actor, at Scope) bool {
	if at.Level() == LevelInstance {
		return a.Root && !a.IsAnonymous()
	}
	return access.CanRead(a, at.Target())
}

// CanEdit reports whether the actor may change settings at the scope.
func CanEdit(a access.Actor, at Scope) bool {
	return access.Can(a, access.Action{Name: CmdSet, MinRole: access.RoleAdmin}, at.Target())
}

// List resolves every key that can be set at the scope's level or below it.
// An actor who cannot view the scope is refused `forbidden` where they can
// see the container and `not_found` elsewhere (AD-4).
func (r *CascadeReader) List(ctx context.Context, a access.Actor, at Scope) (Settings, error) {
	if !CanView(a, at) {
		if at.Level() != LevelInstance && access.Visible(a, at.Target()) {
			return Settings{}, pipeline.Errorf(pipeline.CodeForbidden, "settings not allowed on %s", at.Level())
		}
		return Settings{}, pipeline.Errorf(pipeline.CodeNotFound, "%s not found", at.Level())
	}
	rows, full, found, err := r.store.Chain(ctx, at)
	if err != nil {
		return Settings{}, err
	}
	if !found {
		return Settings{}, pipeline.Errorf(pipeline.CodeNotFound, "%s not found", at.Level())
	}
	lvl := full.Level()
	out := Settings{Level: lvl, ScopeID: full.ID(lvl), CanEdit: CanEdit(a, full), Settings: []Effective{}}
	for _, d := range registry {
		if d.Key == KeyLogo && (lvl == LevelInstance || (lvl == LevelProject && !projectLogosAllowed(rows))) {
			continue
		}
		if slices.ContainsFunc(d.Levels, func(l Level) bool { return l.depth() >= lvl.depth() }) {
			out.Settings = append(out.Settings, Resolve(d, rows, lvl))
		}
	}
	return out, nil
}

// ---- in-transaction access --------------------------------------------------

// CascadePort is the tx port key of CascadeTx.
const CascadePort = "settings.cascade"

// CascadeTx is the cascade bound to a write transaction. On an org file it
// reads the instance rows too, so locks set at the instance apply.
type CascadeTx interface {
	Chain(ctx context.Context, at Scope) (rows []Row, full Scope, found bool, err error)
	Put(ctx context.Context, r Row) error
	Delete(ctx context.Context, level Level, scopeID, key string) error
	// Applied refreshes what the store derives from key at this file's
	// scopes (the workspaces' effective KB switch).
	Applied(ctx context.Context, key string) error
}

// ResolveTx resolves key at a scope inside a transaction, for commands
// that use a setting (a new project copying its templates).
func ResolveTx(ctx context.Context, tx pipeline.Tx, key string, at Scope) (Effective, error) {
	def, ok := Lookup(key)
	if !ok {
		return Effective{}, pipeline.Errorf(pipeline.CodeValidation, "unknown setting %q", key)
	}
	rows, full, found, err := tx.Port(CascadePort).(CascadeTx).Chain(ctx, at)
	if err != nil {
		return Effective{}, err
	}
	if !found {
		return Effective{}, pipeline.Errorf(pipeline.CodeNotFound, "%s not found", at.Level())
	}
	return Resolve(def, rows, full.Level()), nil
}

// ---- commands ---------------------------------------------------------------

const (
	CmdSet   = "settings.Set"
	CmdClear = "settings.Clear"
	CmdLock  = "settings.Lock"
	// AuditSettingChanged is the audit kind of an instance setting change
	// (root_access is a security setting, FR-71).
	AuditSettingChanged = "setting_changed"
)

// At names where a command changes a key: the level and the container's id
// (the organization's id for org, empty for the instance).
type At struct {
	OrgID   string `json:"orgId,omitempty"`
	Level   Level  `json:"level"`
	ScopeID string `json:"scopeId,omitempty"`
	Key     string `json:"key"`
}

func (a At) scope() Scope {
	s := Scope{OrgID: a.OrgID}
	switch a.Level {
	case LevelWorkspace:
		s.WorkspaceID = a.ScopeID
	case LevelProject:
		s.ProjectID = a.ScopeID
	case LevelInstance:
		s.OrgID = ""
	}
	return s
}

func (a At) file() pipeline.FileRef {
	if a.Level == LevelInstance {
		return pipeline.InstanceFile()
	}
	return pipeline.OrgFile(a.OrgID)
}

func (a At) target() access.Target {
	if !a.Level.Valid() {
		return access.Target{Kind: "instance"}
	}
	return a.scope().Target()
}

func (a At) audit() string {
	if a.Level == LevelInstance {
		return AuditSettingChanged
	}
	return ""
}

// check validates the key and level and returns the key's declaration.
func (a *At) check() (Def, error) {
	def, ok := Lookup(a.Key)
	if !ok {
		return Def{}, pipeline.Errorf(pipeline.CodeValidation, "unknown setting %q", a.Key)
	}
	if def.ReadOnly {
		return Def{}, pipeline.Errorf(pipeline.CodeValidation, "%s is read-only", a.Key)
	}
	if !a.Level.Valid() {
		return Def{}, pipeline.Errorf(pipeline.CodeValidation, "level must be instance, org, workspace or project")
	}
	if !slices.Contains(def.Levels, a.Level) {
		return Def{}, pipeline.Errorf(pipeline.CodeValidation, "%s cannot be set at the %s level", a.Key, a.Level).
			WithDetails(map[string]any{"levels": def.Levels})
	}
	switch a.Level {
	case LevelInstance:
		if a.OrgID != "" || a.ScopeID != "" {
			return Def{}, pipeline.Errorf(pipeline.CodeValidation, "instance settings take no orgId or scopeId")
		}
	case LevelOrg:
		if a.ScopeID != "" && a.ScopeID != a.OrgID {
			return Def{}, pipeline.Errorf(pipeline.CodeValidation, "an org setting's scopeId is the orgId")
		}
		a.ScopeID = a.OrgID
		if a.OrgID == "" {
			return Def{}, pipeline.Errorf(pipeline.CodeValidation, "orgId is required")
		}
	default:
		if a.OrgID == "" || a.ScopeID == "" {
			return Def{}, pipeline.Errorf(pipeline.CodeValidation, "orgId and scopeId are required")
		}
	}
	return def, nil
}

// prepare loads the chain and refuses a key locked above.
func (a *At) prepare(ctx context.Context, tx pipeline.Tx) (Def, CascadeTx, []Row, error) {
	def, err := a.check()
	if err != nil {
		return def, nil, nil, err
	}
	p := tx.Port(CascadePort).(CascadeTx)
	rows, _, found, err := p.Chain(ctx, a.scope())
	if err != nil {
		return def, nil, nil, err
	}
	if !found {
		return def, nil, nil, pipeline.Errorf(pipeline.CodeNotFound, "%s not found", a.Level)
	}
	if a.Key == KeyLogo && a.Level == LevelProject && !projectLogosAllowed(rows) {
		return def, nil, nil, pipeline.Errorf(pipeline.CodeForbidden, "project logos are disabled by the workspace")
	}
	if l, locked := lockedAbove(def, rows, a.Level); locked {
		return def, nil, nil, pipeline.Errorf(pipeline.CodeLocked, "%s is locked at the %s level", a.Key, l).
			WithDetails(map[string]any{"lockedAt": l})
	}
	return def, p, rows, nil
}

func own(rows []Row, l Level, key string) (Row, bool) {
	for _, r := range rows {
		if r.Level == l && r.Key == key {
			return r, true
		}
	}
	return Row{}, false
}

// after re-reads the chain and returns the key's new effective value.
func (a *At) after(ctx context.Context, p CascadeTx, def Def) (Effective, error) {
	if err := p.Applied(ctx, a.Key); err != nil {
		return Effective{}, err
	}
	rows, _, _, err := p.Chain(ctx, a.scope())
	if err != nil {
		return Effective{}, err
	}
	return Resolve(def, rows, a.Level), nil
}

// Set sets a key at a level (FR-17). A lock at this level stays.
type Set struct {
	At
	Value json.RawMessage `json:"value"`
}

func (c *Set) File() pipeline.FileRef                          { return c.file() }
func (c *Set) Target() access.Target                           { return c.target() }
func (*Set) Action() string                                    { return CmdSet }
func (*Set) Affects(pipeline.Tx) ([]pipeline.ItemRef, error)   { return nil, nil }
func (*Set) MutatesItem() bool                                 { return false }
func (*Set) History() pipeline.HistoryPolicy                   { return pipeline.HistoryNone }
func (*Set) Inverse() *pipeline.Inverse                        { return nil }
func (c *Set) Audit() string                                   { return c.audit() }
func (c *Set) AuditDetails() map[string]any                    { return details(c.At, "set", c.Value) }
func (c *Clear) AuditDetails() map[string]any                  { return details(c.At, "clear", nil) }
func (c *Lock) AuditDetails() map[string]any                   { return details(c.At, lockWord(c.Locked), nil) }
func lockWord(b bool) string                                   { return map[bool]string{true: "lock", false: "unlock"}[b] }
func (c *Clear) File() pipeline.FileRef                        { return c.file() }
func (c *Clear) Target() access.Target                         { return c.target() }
func (*Clear) Action() string                                  { return CmdClear }
func (*Clear) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (*Clear) MutatesItem() bool                               { return false }
func (*Clear) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (*Clear) Inverse() *pipeline.Inverse                      { return nil }
func (c *Clear) Audit() string                                 { return c.audit() }
func (c *Lock) File() pipeline.FileRef                         { return c.file() }
func (c *Lock) Target() access.Target                          { return c.target() }
func (*Lock) Action() string                                   { return CmdLock }
func (*Lock) Affects(pipeline.Tx) ([]pipeline.ItemRef, error)  { return nil, nil }
func (*Lock) MutatesItem() bool                                { return false }
func (*Lock) History() pipeline.HistoryPolicy                  { return pipeline.HistoryNone }
func (*Lock) Inverse() *pipeline.Inverse                       { return nil }
func (c *Lock) Audit() string                                  { return c.audit() }

func details(a At, op string, v json.RawMessage) map[string]any {
	d := map[string]any{"key": a.Key, "level": a.Level, "op": op}
	if a.ScopeID != "" {
		d["scopeId"] = a.ScopeID
	}
	if v != nil {
		d["value"] = string(v)
	}
	return d
}

// Clear removes a level's own value, and its lock: the level inherits again
// (FR-19 "revert to inherited").
type Clear struct{ At }

// Lock locks (or unlocks) a key at a level for every level below (FR-18).
// Locking a level that leaves the key unset stores the value it has now.
// Only the level that set a lock can unlock it.
type Lock struct {
	At
	Locked bool `json:"locked"`
}

// Changed is implemented by the three commands, so the store can refresh
// what it derives from an instance key after commit.
type Changed interface {
	ChangedKey() (Level, string)
}

func (a At) ChangedKey() (Level, string) { return a.Level, a.Key }

func init() {
	pipeline.Register(CmdSet, access.RoleAdmin, set)
	pipeline.Register(CmdClear, access.RoleAdmin, clearSetting)
	pipeline.Register(CmdLock, access.RoleAdmin, lock)
}

func set(ctx context.Context, tx pipeline.Tx, a access.Actor, c *Set) (any, error) {
	def, p, rows, err := c.prepare(ctx, tx)
	if err != nil {
		return nil, err
	}
	if len(c.Value) == 0 {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "value is required")
	}
	v, err := def.Normalize(c.Value)
	if err != nil {
		return nil, err
	}
	r, _ := own(rows, c.Level, c.Key)
	r.Level, r.ScopeID, r.Key, r.Value, r.UpdatedBy, r.UpdatedAt = c.Level, c.ScopeID, c.Key, v, a.UserID, time.Now().UTC()
	if err := p.Put(ctx, r); err != nil {
		return nil, err
	}
	return c.after(ctx, p, def)
}

func clearSetting(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *Clear) (any, error) {
	def, p, _, err := c.prepare(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := p.Delete(ctx, c.Level, c.ScopeID, c.Key); err != nil {
		return nil, err
	}
	return c.after(ctx, p, def)
}

func lock(ctx context.Context, tx pipeline.Tx, a access.Actor, c *Lock) (any, error) {
	if c.Key == KeyLogo {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "logos are local to one level and cannot be locked")
	}
	def, p, rows, err := c.prepare(ctx, tx)
	if err != nil {
		return nil, err
	}
	r, ok := own(rows, c.Level, c.Key)
	if !ok {
		if !c.Locked {
			return c.after(ctx, p, def)
		}
		r = Row{Level: c.Level, ScopeID: c.ScopeID, Key: c.Key, Value: Resolve(def, rows, c.Level).Value}
	}
	r.Locked, r.UpdatedBy, r.UpdatedAt = c.Locked, a.UserID, time.Now().UTC()
	if err := p.Put(ctx, r); err != nil {
		return nil, err
	}
	return c.after(ctx, p, def)
}
