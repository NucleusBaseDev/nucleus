package org

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

func init() {
	pipeline.Register(CmdSetupRoot, access.RolePublic, setupRoot)
	pipeline.Register(CmdInitRootPassword, access.RoleRoot, initRootPassword)
	pipeline.Register(CmdSignIn, access.RolePublic, signIn)
	pipeline.Register(CmdSignOut, access.RoleNone, signOut)
	pipeline.Register(CmdRecordSignInLimited, access.RolePublic, recordSignInLimited)
	pipeline.Register(CmdRecordLocalUnlock, access.RolePublic, recordLocalUnlock)
	// Root and the holders of the create-organization permission (FR-11):
	// they are Admin on the KindOrgCreation target.
	pipeline.Register(CmdCreateOrg, access.RoleAdmin, createOrg)
	pipeline.Register(CmdRenameOrg, access.RoleAdmin, renameOrg)
	pipeline.Register(CmdRenameWorkspace, access.RoleAdmin, renameWorkspace)
	pipeline.Register(CmdSetOrgMode, access.RoleAdmin, setOrgMode)
	// Organization admins add workspaces (FR-14); API only, no MCP tool.
	pipeline.Register(CmdCreateWorkspace, access.RoleAdmin, createWorkspace)
	// Any signed-in user, on their own tokens; never an agent (UserOnly).
	pipeline.Register(CmdCreateAccessToken, access.RoleNone, createAccessToken)
	pipeline.Register(CmdRevokeAccessToken, access.RoleNone, revokeAccessToken)
}

var now = func() time.Time { return time.Now().UTC() }

func instancePort(tx pipeline.Tx) InstancePort { return tx.Port(PortInstance).(InstancePort) }
func orgFilePort(tx pipeline.Tx) OrgFilePort   { return tx.Port(PortOrgFile).(OrgFilePort) }

// instanceCmd holds the declarations shared by instance commands that change
// no org item.
type instanceCmd struct{}

func (instanceCmd) File() pipeline.FileRef                          { return pipeline.InstanceFile() }
func (instanceCmd) Target() access.Target                           { return access.Target{Kind: "instance"} }
func (instanceCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (instanceCmd) MutatesItem() bool                               { return false }
func (instanceCmd) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (instanceCmd) Inverse() *pipeline.Inverse                      { return nil }

// freshActor is for the commands that decide who may use the instance: accounts,
// roles and tokens. Dispatch reads the actor again in the transaction, so one
// who was deactivated or lost a role while the request was on its way changes
// nothing (pipeline.ActorRefresher).
type freshActor struct{}

func (freshActor) RefreshActor() {}

// SessionResult is the result of a command that signs a user in. It never
// carries the session id: the adapter keeps that and sets the cookie.
type SessionResult struct {
	Authenticated bool   `json:"authenticated"`
	UserID        string `json:"userId,omitempty"`
	Username      string `json:"username,omitempty"`
	Root          bool   `json:"root,omitempty"`
	// Reason explains a refusal the user can act on ("deactivated").
	Reason string `json:"reason,omitempty"`
}

// ---- org.SetupRoot ----------------------------------------------------------

// SetupRoot claims root with the one-time setup token and signs root in. The
// new password never enters the payload: the adapter hashes it first with
// PrepareNewPassword, and SessionHash and BrowserHash (the browser to
// remember, or "") are set by the adapter, never the client.
// Nothing about it is stored for replay (pipeline.NoStoredResult).
type SetupRoot struct {
	instanceCmd
	Token       string `json:"token"`
	SessionHash string `json:"sessionHash"`
	BrowserHash string `json:"browserHash"`
}

func (c *SetupRoot) Action() string  { return CmdSetupRoot }
func (c *SetupRoot) Audit() string   { return AuditRootSetup }
func (c *SetupRoot) NoStoredResult() {}
func (c *SetupRoot) AuditDetails() map[string]any {
	return map[string]any{"userId": RootUserID, "source": "setup_token"}
}

func setupRoot(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetupRoot) (any, error) {
	p := instancePort(tx)
	root, err := rootUser(ctx, p)
	if err != nil {
		return nil, err
	}
	if root.PasswordHash != "" {
		return nil, shared.Invalid("token_used", "root is already set up; the setup token was used")
	}
	if !setupTokenMatches(c.Token) {
		return nil, shared.Invalid("token_invalid", "setup token is not valid")
	}
	hash, err := preparedHash(ctx)
	if err != nil {
		return nil, err
	}
	if !validSessionHash(c.SessionHash) {
		return nil, shared.Invalid("session", "missing session")
	}
	if err := checkBrowserHash(c.BrowserHash); err != nil {
		return nil, err
	}
	if err := p.SetPasswordHash(ctx, RootUserID, hash); err != nil {
		return nil, err
	}
	t := now()
	if err := p.InsertSession(ctx, Session{Hash: c.SessionHash, UserID: RootUserID, CreatedAt: t, LastSeenAt: t}); err != nil {
		return nil, err
	}
	if err := rememberBrowser(ctx, p, RootUserID, c.BrowserHash, t); err != nil {
		return nil, err
	}
	return SessionResult{Authenticated: true, UserID: RootUserID, Username: root.Username, Root: true}, nil
}

func rootUser(ctx context.Context, p InstancePort) (User, error) {
	root, ok, err := p.UserByID(ctx, RootUserID)
	if err != nil {
		return User{}, err
	}
	if !ok {
		return User{}, pipeline.Errorf(pipeline.CodeUnavailable, "root user missing")
	}
	return root, nil
}

// ---- org.InitRootPassword ---------------------------------------------------

// InitRootPassword sets root's first password from NUCLEUS_ROOT_PASSWORD. It
// is dispatched by `serve` only, as root, with the hash from
// PrepareNewPassword; the adapter never accepts it.
type InitRootPassword struct {
	instanceCmd
}

func (c *InitRootPassword) Action() string  { return CmdInitRootPassword }
func (c *InitRootPassword) Audit() string   { return AuditRootSetup }
func (c *InitRootPassword) NoStoredResult() {}
func (c *InitRootPassword) AuditDetails() map[string]any {
	return map[string]any{"userId": RootUserID, "source": "env"}
}

func initRootPassword(ctx context.Context, tx pipeline.Tx, _ access.Actor, _ *InitRootPassword) (any, error) {
	p := instancePort(tx)
	root, err := rootUser(ctx, p)
	if err != nil {
		return nil, err
	}
	if root.PasswordHash != "" {
		return nil, shared.Invalid("already_set", "root already has a password")
	}
	hash, err := preparedHash(ctx)
	if err != nil {
		return nil, err
	}
	if err := p.SetPasswordHash(ctx, RootUserID, hash); err != nil {
		return nil, err
	}
	return map[string]string{"userId": RootUserID}, nil
}

// ---- org.SignIn -------------------------------------------------------------

// SignIn signs a user in after Reader.CheckSignIn verified the password
// outside the write transaction (the check travels in ctx; the password
// never enters the payload). A failed sign-in still commits: its audit row is
// the record (AD-30), and the adapter answers `unauthenticated`. Nothing is
// stored for replay (pipeline.NoStoredResult).
type SignIn struct {
	instanceCmd
	Username    string `json:"username"`
	SessionHash string `json:"sessionHash"`
	// BrowserHash is the browser to remember for the user once the sign-in
	// succeeds, or ""; like SessionHash, only the adapter sets it.
	BrowserHash string `json:"browserHash"`

	failed   bool
	user     User
	userSeen bool
}

func (c *SignIn) Action() string  { return CmdSignIn }
func (c *SignIn) NoStoredResult() {}
func (c *SignIn) Audit() string {
	if c.failed {
		return AuditSignInFailed
	}
	return AuditSignIn
}

// AuditDetails names the user only when the username is a real account: a
// failed attempt may have a password typed into the username field.
func (c *SignIn) AuditDetails() map[string]any {
	if !c.userSeen {
		return nil
	}
	return map[string]any{"userId": c.user.ID, "username": c.user.Username}
}

func signIn(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SignIn) (any, error) {
	if !validSessionHash(c.SessionHash) {
		return nil, shared.Invalid("session", "missing session")
	}
	if err := checkBrowserHash(c.BrowserHash); err != nil {
		return nil, err
	}
	check, ok := ctx.Value(signInKey).(signInCheck)
	if !ok || check.fold != foldName(c.Username) {
		return nil, pipeline.Errorf(pipeline.CodeUnavailable, "sign-in was not checked")
	}
	p := instancePort(tx)
	u, found, err := p.UserByUsername(ctx, check.fold)
	if err != nil {
		return nil, err
	}
	c.user, c.userSeen = u, found
	t := now()
	if found {
		if err := p.DeleteExpiredSessions(ctx, u.ID, t); err != nil {
			return nil, err
		}
	}
	// The verified hash must still be the user's (no change since the check).
	if !check.match || !found || u.ID != check.userID || u.PasswordHash != check.hash {
		c.failed = true
		return SessionResult{Authenticated: false}, nil
	}
	if u.Deactivated {
		c.failed = true
		return SessionResult{Authenticated: false, Reason: "deactivated"}, nil
	}
	if err := p.InsertSession(ctx, Session{Hash: c.SessionHash, UserID: u.ID, CreatedAt: t, LastSeenAt: t}); err != nil {
		return nil, err
	}
	if err := rememberBrowser(ctx, p, u.ID, c.BrowserHash, t); err != nil {
		return nil, err
	}
	return SessionResult{Authenticated: true, UserID: u.ID, Username: u.Username, Root: u.Root}, nil
}

// ---- org.RecordSignInLimited ------------------------------------------------

// RecordSignInLimited is the audit record of a sign-in refused by the rate
// limiter. It is dispatched by the adapter only, carries nothing identifying
// and stores no result.
type RecordSignInLimited struct {
	instanceCmd
}

func (c *RecordSignInLimited) Action() string  { return CmdRecordSignInLimited }
func (c *RecordSignInLimited) Audit() string   { return AuditSignInLimited }
func (c *RecordSignInLimited) NoStoredResult() {}

func recordSignInLimited(context.Context, pipeline.Tx, access.Actor, *RecordSignInLimited) (any, error) {
	return nil, nil
}

// NormalizeUsername is the shared sign-in and recovery key normalization.
func NormalizeUsername(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func foldName(s string) string          { return NormalizeUsername(s) }

// RecordLocalUnlock verifies the account and commits its audit record before
// the local control clears the in-memory limiter. Public adapters reject it.
type RecordLocalUnlock struct {
	instanceCmd
	Username string `json:"username"`
	user     User
}

func (c *RecordLocalUnlock) Action() string  { return CmdRecordLocalUnlock }
func (c *RecordLocalUnlock) Audit() string   { return AuditLocalUnlock }
func (c *RecordLocalUnlock) NoStoredResult() {}
func (c *RecordLocalUnlock) AuditDetails() map[string]any {
	return map[string]any{"userId": c.user.ID, "username": c.user.Username, "source": "local"}
}
func recordLocalUnlock(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RecordLocalUnlock) (any, error) {
	u, found, err := instancePort(tx).UserByUsername(ctx, foldName(c.Username))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, shared.NotFound("account")
	}
	c.user = u
	return nil, nil
}

// ---- org.SignOut ------------------------------------------------------------

// SignOut deletes the actor's current session. SessionHash is set by the
// adapter from the request's cookie.
type SignOut struct {
	instanceCmd
	SessionHash string `json:"sessionHash"`
}

func (c *SignOut) Action() string { return CmdSignOut }
func (c *SignOut) Audit() string  { return AuditSignOut }

func signOut(ctx context.Context, tx pipeline.Tx, a access.Actor, c *SignOut) (any, error) {
	if err := instancePort(tx).DeleteSession(ctx, c.SessionHash, a.UserID); err != nil {
		return nil, err
	}
	return map[string]bool{"signedOut": true}, nil
}

// ---- org.CreateOrg ----------------------------------------------------------

// CreateOrg creates an organization with its first workspace (named like the
// org, KB enabled, Home folder created). It is one of the AD-2 cross-file
// commands: the org file is seeded first, the registry row in instance.db
// last, and both steps are idempotent so a retry with the same command id
// finishes the job.
type CreateOrg struct {
	instanceCmd
	OrgID string `json:"orgId"`
	Name  string `json:"name"`
}

func (c *CreateOrg) Action() string        { return CmdCreateOrg }
func (c *CreateOrg) Target() access.Target { return access.Target{Kind: access.KindOrgCreation} }
func (c *CreateOrg) Audit() string         { return AuditOrgCreated }
func (c *CreateOrg) AuditDetails() map[string]any {
	return map[string]any{"orgId": c.OrgID, "name": strings.TrimSpace(c.Name)}
}

// CreateOrgResult is the created (or already existing) organization.
type CreateOrgResult struct {
	OrgID      string      `json:"orgId"`
	Name       string      `json:"name"`
	Mode       string      `json:"mode,omitempty"`
	Workspaces []Workspace `json:"workspaces"`
}

func createOrg(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateOrg) (any, error) {
	if !shared.IsUUIDv7(c.OrgID) {
		return nil, shared.Invalid("org_id", "orgId must be a lowercase UUIDv7")
	}
	name, err := containerName(c.Name, "organization")
	if err != nil {
		return nil, err
	}
	fold := strings.ToLower(name)
	p := instancePort(tx)

	reg, exists, err := p.RegistryOrg(ctx, c.OrgID)
	if err != nil {
		return nil, err
	}
	if exists {
		// A create whose id already exists returns that entity (AD-13),
		// read as registered; nothing is seeded again.
		o, ws, ok, err := p.ReadOrgFile(ctx, c.OrgID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return CreateOrgResult{OrgID: reg.ID, Name: reg.Name, Workspaces: []Workspace{}}, nil
		}
		if ws == nil {
			ws = []Workspace{}
		}
		return CreateOrgResult{OrgID: reg.ID, Name: reg.Name, Mode: o.Mode, Workspaces: ws}, nil
	}
	if taken, err := p.OrgNameTaken(ctx, fold, c.OrgID); err != nil {
		return nil, err
	} else if taken {
		return nil, shared.Invalid("name_taken", "an organization with that name already exists")
	}

	// Step 1: the org file, with the org row and its first workspace. A file
	// left by an earlier attempt keeps its org row and name.
	t := now()
	var res CreateOrgResult
	err = p.SeedOrgFile(ctx, c.OrgID, func(f OrgFilePort) error {
		o, ok, err := f.Org(ctx)
		if err != nil {
			return err
		}
		if !ok {
			o = Org{ID: c.OrgID, Name: name, CreatedBy: a.UserID, CreatedAt: t}
			if err := f.InsertOrg(ctx, o); err != nil {
				return err
			}
		}
		ws, err := f.Workspaces(ctx)
		if err != nil {
			return err
		}
		if len(ws) == 0 {
			w := Workspace{
				ID: uuid.NewV7().String(), Name: o.Name, KBEnabled: true,
				KBID: uuid.NewV7().String(), HomeFolderID: uuid.NewV7().String(),
				CreatedBy: a.UserID, CreatedAt: t,
			}
			if err := f.InsertWorkspace(ctx, w); err != nil {
				return err
			}
			ws = []Workspace{w}
		}
		res = CreateOrgResult{OrgID: o.ID, Name: o.Name, Mode: o.Mode, Workspaces: ws}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Step 2: the registry row, last, under the org file's name so the two
	// never disagree.
	regFold := strings.ToLower(res.Name)
	if regFold != fold {
		if taken, err := p.OrgNameTaken(ctx, regFold, c.OrgID); err != nil {
			return nil, err
		} else if taken {
			return nil, shared.Invalid("name_taken", "an organization with that name already exists")
		}
	}
	if err := p.InsertRegistry(ctx, RegistryOrg{
		ID: c.OrgID, Name: res.Name, NameFold: regFold, Status: "active", CreatedBy: a.UserID, CreatedAt: t,
	}); err != nil {
		return nil, err
	}
	// A creator other than root administers what they created (owner
	// decision 2026-12-10); root holds no grants (FR-12).
	if !a.Root {
		if err := grantPort(tx).PutGrant(ctx, GrantRow{
			UserID: a.UserID, OrgID: c.OrgID, Kind: ResourceOrg, ID: c.OrgID,
			Role: access.RoleAdmin.String(), GrantedBy: a.UserID, CreatedAt: t,
		}); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// ---- org.SetOrgMode ---------------------------------------------------------

// SetOrgMode stores FR-6's "Just me" (solo) or "A team" (team) choice as a
// plain org attribute.
type SetOrgMode struct {
	OrgID string `json:"orgId"`
	Mode  string `json:"mode"`
}

func (c *SetOrgMode) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *SetOrgMode) Target() access.Target {
	return access.Target{Kind: "org", ID: c.OrgID, OrgID: c.OrgID}
}
func (c *SetOrgMode) Action() string { return CmdSetOrgMode }
func (c *SetOrgMode) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) {
	return []pipeline.ItemRef{{Kind: "org", ID: c.OrgID}}, nil
}
func (c *SetOrgMode) MutatesItem() bool               { return true }
func (c *SetOrgMode) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (c *SetOrgMode) Inverse() *pipeline.Inverse      { return nil }
func (c *SetOrgMode) Audit() string                   { return "" }

func setOrgMode(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetOrgMode) (any, error) {
	if c.Mode != ModeSolo && c.Mode != ModeTeam {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "mode must be solo or team").
			WithDetails(map[string]any{"reason": "mode", "valid": []string{ModeSolo, ModeTeam}})
	}
	f := orgFilePort(tx)
	if reg, err := f.Registered(ctx); err != nil {
		return nil, err
	} else if !reg {
		return nil, shared.NotFound("organization")
	}
	ok, err := f.SetMode(ctx, c.Mode)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound("organization")
	}
	return map[string]string{"orgId": c.OrgID, "mode": c.Mode}, nil
}

// ---- org.CreateWorkspace ----------------------------------------------------

// CreateWorkspace adds a workspace to an organization (FR-14), with its KB
// and Home folder. The KB inherits kb_enabled from the cascade (off unless
// the organization or instance sets it on). Names follow the organization
// name rules and are unique in the organization, case ignored.
type CreateWorkspace struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
}

func (c *CreateWorkspace) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *CreateWorkspace) Target() access.Target {
	return access.Target{Kind: "org", ID: c.OrgID, OrgID: c.OrgID}
}
func (c *CreateWorkspace) Action() string { return CmdCreateWorkspace }
func (c *CreateWorkspace) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) {
	return []pipeline.ItemRef{{Kind: "org", ID: c.OrgID}}, nil
}
func (c *CreateWorkspace) MutatesItem() bool               { return true }
func (c *CreateWorkspace) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (c *CreateWorkspace) Inverse() *pipeline.Inverse      { return nil }
func (c *CreateWorkspace) Audit() string                   { return AuditWorkspaceCreated }
func (c *CreateWorkspace) AuditDetails() map[string]any {
	return map[string]any{"orgId": c.OrgID, "workspaceId": c.WorkspaceID, "name": strings.TrimSpace(c.Name)}
}

func createWorkspace(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateWorkspace) (any, error) {
	if !shared.IsUUIDv7(c.WorkspaceID) {
		return nil, shared.Invalid("workspace_id", "workspaceId must be a lowercase UUIDv7")
	}
	name, err := containerName(c.Name, "workspace")
	if err != nil {
		return nil, err
	}
	f := orgFilePort(tx)
	if reg, err := f.Registered(ctx); err != nil {
		return nil, err
	} else if !reg {
		return nil, shared.NotFound("organization")
	}
	ws, err := f.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	fold := strings.ToLower(name)
	for _, w := range ws {
		if w.ID == c.WorkspaceID {
			return w, nil // AD-13: a create whose id exists returns it
		}
		if strings.ToLower(w.Name) == fold {
			return nil, shared.Invalid("name_taken", "a workspace with that name already exists")
		}
	}
	w := Workspace{
		ID: c.WorkspaceID, Name: name, KBID: uuid.NewV7().String(), HomeFolderID: uuid.NewV7().String(),
		CreatedBy: a.UserID, CreatedAt: now(),
	}
	if err := f.InsertWorkspace(ctx, w); err != nil {
		return nil, err
	}
	// The result carries the KB switch as the cascade resolved it.
	if ws, err = f.Workspaces(ctx); err != nil {
		return nil, err
	}
	for _, x := range ws {
		if x.ID == w.ID {
			return x, nil
		}
	}
	return w, nil
}

func containerName(raw, kind string) (string, error) {
	name := strings.TrimSpace(raw)
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "", shared.Invalid("name_empty", "%s name is empty", kind)
	case n > maxOrgNameLen:
		return "", shared.Invalid("name_long", "%s name is over %d characters", kind, maxOrgNameLen)
	}
	return name, nil
}

// RenameOrg updates the canonical registry name. The org file retains its creation seed.
type RenameOrg struct {
	instanceCmd
	OrgID string `json:"orgId"`
	Name  string `json:"name"`
}

func (c *RenameOrg) Target() access.Target { return orgTarget(c.OrgID) }
func (*RenameOrg) Action() string          { return CmdRenameOrg }
func (*RenameOrg) Audit() string           { return "org_renamed" }
func (c *RenameOrg) AuditDetails() map[string]any {
	return map[string]any{"orgId": c.OrgID, "name": strings.TrimSpace(c.Name)}
}

func renameOrg(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RenameOrg) (any, error) {
	p := instancePort(tx)
	reg, ok, err := p.RegistryOrg(ctx, c.OrgID)
	if err != nil {
		return nil, err
	}
	if !ok || reg.Status != StatusActive {
		return nil, shared.NotFound("organization")
	}
	name, err := containerName(c.Name, "organization")
	if err != nil {
		return nil, err
	}
	fold := strings.ToLower(name)
	if taken, err := p.OrgNameTaken(ctx, fold, c.OrgID); err != nil {
		return nil, err
	} else if taken {
		return nil, shared.Invalid("name_taken", "an organization with that name already exists")
	}
	if err := p.RenameRegistryOrg(ctx, c.OrgID, name, fold); err != nil {
		return nil, err
	}
	return OrgSummary{ID: c.OrgID, Name: name}, nil
}

type RenameWorkspace struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
}

func (c *RenameWorkspace) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *RenameWorkspace) Target() access.Target {
	return access.Target{Kind: ResourceWorkspace, OrgID: c.OrgID, ID: c.WorkspaceID}
}
func (*RenameWorkspace) Action() string { return CmdRenameWorkspace }
func (c *RenameWorkspace) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) {
	return []pipeline.ItemRef{{Kind: ResourceWorkspace, ID: c.WorkspaceID}}, nil
}
func (*RenameWorkspace) MutatesItem() bool               { return true }
func (*RenameWorkspace) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (*RenameWorkspace) Inverse() *pipeline.Inverse      { return nil }
func (*RenameWorkspace) Audit() string                   { return "" }

func renameWorkspace(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RenameWorkspace) (any, error) {
	f := orgFilePort(tx)
	if ok, err := f.Registered(ctx); err != nil {
		return nil, err
	} else if !ok {
		return nil, shared.NotFound("organization")
	}
	name, err := containerName(c.Name, "workspace")
	if err != nil {
		return nil, err
	}
	ws, err := f.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	var current Workspace
	fold := strings.ToLower(name)
	for _, w := range ws {
		if w.ID == c.WorkspaceID {
			current = w
		} else if strings.ToLower(w.Name) == fold {
			return nil, shared.Invalid("name_taken", "a workspace with that name already exists")
		}
	}
	if current.ID == "" {
		return nil, shared.NotFound("workspace")
	}
	if err := f.RenameWorkspace(ctx, current.ID, name); err != nil {
		return nil, err
	}
	current.Name = name
	return current, nil
}
