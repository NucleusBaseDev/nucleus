// Package org owns the instance's accounts and the organization hierarchy at
// its top: root setup, users and sessions in instance.db, and organizations
// with their first workspace and knowledge base (CAP-1, CAP-2).
//
// Every write is a command registered in init and run by pipeline.Dispatch.
// Storage is reached only through the ports below, implemented in
// store/sqlite; reads go through Reader, which filters by access.
package org

import (
	"context"
	"time"
)

// RootUserID is the id of the root user, created by the instance migration.
const RootUserID = "00000000-0000-7000-8000-000000000001"

// Command names (AD-18 `/api/v1/cmd/<module>.<Command>`).
const (
	CmdSetupRoot        = "org.SetupRoot"
	CmdInitRootPassword = "org.InitRootPassword"
	CmdSignIn           = "org.SignIn"
	CmdSignOut          = "org.SignOut"
	CmdCreateOrg        = "org.CreateOrg"
	CmdSetOrgMode       = "org.SetOrgMode"
	CmdRenameOrg        = "org.RenameOrg"
	CmdRenameWorkspace  = "org.RenameWorkspace"
	CmdCreateWorkspace  = "org.CreateWorkspace"
	// CmdRecordSignInLimited audits a sign-in the rate limiter refused.
	CmdRecordSignInLimited = "org.RecordSignInLimited"
	CmdRecordLocalUnlock   = "org.RecordLocalUnlock"
	CmdCreateAccessToken   = "org.CreateAccessToken"
	CmdRevokeAccessToken   = "org.RevokeAccessToken"
	CmdChangePassword      = "org.ChangePassword"
	CmdResetPassword       = "org.ResetPassword"
	CmdSetUserActive       = "org.SetUserActive"
	CmdSetOrgCreator       = "org.SetOrgCreator"
	// CmdRecordRootAccess audits root entering an organization (FR-12).
	CmdRecordRootAccess = "org.RecordRootAccess"
)

// Audit kinds (FR-71).
const (
	AuditRootSetup         = "root_setup"
	AuditSignIn            = "sign_in"
	AuditSignInFailed      = "sign_in_failed"
	AuditSignOut           = "sign_out"
	AuditOrgCreated        = "org_created"
	AuditSignInLimited     = "sign_in_rate_limited"
	AuditLocalUnlock       = "sign_in_local_unlock"
	AuditTokenCreated      = "access_token_created"
	AuditTokenRevoked      = "access_token_revoked"
	AuditPasswordChanged   = "password_changed"
	AuditPasswordReset     = "password_reset"
	AuditUserDeactivated   = "user_deactivated"
	AuditUserActivated     = "user_activated"
	AuditOrgCreatorGranted = "create_org_granted"
	AuditOrgCreatorRevoked = "create_org_revoked"
	AuditRootOrgAccess     = "root_org_access"
	AuditWorkspaceCreated  = "workspace_created"
)

// Session lifetimes (AD-33): 30 days from sign-in at most, and 14 days idle.
const (
	SessionLifetime = 30 * 24 * time.Hour
	SessionIdle     = 14 * 24 * time.Hour
)

// Org modes (FR-6).
const (
	ModeSolo = "solo"
	ModeTeam = "team"
)

// Limits.
const (
	MinPasswordLen = 12
	maxPasswordLen = 1024
	maxOrgNameLen  = 80
	homeFolderName = "Home"
)

// User is a row of instance.db users.
type User struct {
	ID           string
	Username     string
	PasswordHash string // argon2id PHC string, "" when unset
	Root         bool
	Deactivated  bool
	// CreatesOrgs is the stored create-organization permission (FR-11);
	// root holds it whatever is stored.
	CreatesOrgs bool
	// CreatedBy is the user id of the account's creator; "" when unknown.
	CreatedBy string
}

// Session is a stored session: only the SHA-256 of its id (AD-33).
type Session struct {
	Hash       string
	UserID     string
	CreatedAt  time.Time
	LastSeenAt time.Time
}

// SessionInfo is a session joined with its user.
type SessionInfo struct {
	Session
	Username string
	Root     bool
	// RootLimited: root while the root_access setting is off (BEN-30).
	RootLimited bool
	Deactivated bool
	CreatesOrgs bool
	// Grants are the user's grants in active organizations, read with the
	// session (AD-4: per request, never cached).
	Grants []Grant
	// Ancestry resolves targets for those grants.
	Ancestry Ancestry
}

// Valid reports whether the session may be used at now: younger than
// SessionLifetime, seen within SessionIdle, and its user active.
func (s SessionInfo) Valid(now time.Time) bool {
	return !s.Deactivated &&
		now.Before(s.CreatedAt.Add(SessionLifetime)) &&
		now.Before(s.LastSeenAt.Add(SessionIdle))
}

// RegistryOrg is a row of the instance org registry.
type RegistryOrg struct {
	ID        string
	Name      string
	NameFold  string
	Status    string
	CreatedBy string
	CreatedAt time.Time
}

// Org is the organization row in its own file.
type Org struct {
	ID        string
	Name      string
	Mode      string // "", ModeSolo or ModeTeam
	CreatedBy string
	CreatedAt time.Time
}

// Workspace is a workspace with its knowledge base and the KB's Home folder.
type Workspace struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	KBEnabled    bool      `json:"kbEnabled"`
	KBID         string    `json:"kbId"`
	HomeFolderID string    `json:"homeFolderId"`
	CreatedBy    string    `json:"-"`
	CreatedAt    time.Time `json:"-"`
}

// Port keys for pipeline.Tx.Port.
const (
	PortInstance = "org.instance"
	PortOrgFile  = "org.file"
)

// InstancePort is the org module's storage on instance.db, bound to one
// write transaction.
type InstancePort interface {
	BrowserPort

	// UserByUsername looks a user up by lowercased username.
	UserByUsername(ctx context.Context, fold string) (User, bool, error)
	UserByID(ctx context.Context, id string) (User, bool, error)
	SetPasswordHash(ctx context.Context, userID, hash string) error
	InsertSession(ctx context.Context, s Session) error
	// DeleteSession deletes the user's session with this hash.
	DeleteSession(ctx context.Context, hash, userID string) error
	// DeleteExpiredSessions deletes the user's sessions expired at now.
	DeleteExpiredSessions(ctx context.Context, userID string, now time.Time) error
	// DeleteUserSessions deletes every session of the user except the one
	// with keepHash ("" keeps none) and returns how many it deleted.
	DeleteUserSessions(ctx context.Context, userID, keepHash string) (int64, error)
	// SetUserDeactivated stores when the user was deactivated, nil for active.
	SetUserDeactivated(ctx context.Context, userID string, at *time.Time) error
	// SetCreatesOrgs stores the user's create-organization permission.
	SetCreatesOrgs(ctx context.Context, userID string, allowed bool) error
	// UserGrants lists the user's grants in active organizations.
	UserGrants(ctx context.Context, userID string) ([]Grant, error)
	// RecordRootAccessDay stores root's entry into an organization on a UTC
	// day for one credential, pruning earlier days; false when it was
	// already stored.
	RecordRootAccessDay(ctx context.Context, credential, orgID, day string) (bool, error)

	RegistryOrg(ctx context.Context, id string) (RegistryOrg, bool, error)
	// OrgNameTaken reports whether another org already uses the folded name.
	OrgNameTaken(ctx context.Context, fold, exceptID string) (bool, error)
	RenameRegistryOrg(ctx context.Context, id, name, fold string) error
	InsertRegistry(ctx context.Context, r RegistryOrg) error
	// SetOrgStatus sets the registry status, with who trashed it and when
	// ("" and the zero time on a restore).
	SetOrgStatus(ctx context.Context, id, status, by, label string, at time.Time) error
	// DeleteRegistry deletes the org's registry row, its grants and root's
	// entries into it.
	DeleteRegistry(ctx context.Context, id string) error

	// SeedOrgFile is the first step of creating an organization (AD-2): it
	// creates data/orgs/<orgID>.db (and its files/ directory) if needed and
	// runs seed in one committed transaction on that file. Seeds must be
	// idempotent: a retry after a crash finds what an earlier run left.
	SeedOrgFile(ctx context.Context, orgID string, seed func(OrgFilePort) error) error
	// ReadOrgFile reads an org's row and workspaces from its file.
	ReadOrgFile(ctx context.Context, orgID string) (Org, []Workspace, bool, error)

	// TokenByID reads any user's access token, revoked ones included.
	TokenByID(ctx context.Context, id string) (AccessToken, bool, error)
	// TokenNameTaken reports whether the user has an active token with the
	// folded name.
	TokenNameTaken(ctx context.Context, userID, fold string) (bool, error)
	InsertToken(ctx context.Context, t AccessToken) error
	// RevokeToken stamps an active token's revocation time.
	RevokeToken(ctx context.Context, id string, at time.Time) error
	// RevokeUserTokens revokes every active token of the user and returns how
	// many.
	RevokeUserTokens(ctx context.Context, userID string, at time.Time) (int64, error)
}

// OrgFilePort is the org module's storage on one org file, bound to one
// write transaction.
type OrgFilePort interface {
	Org(ctx context.Context) (Org, bool, error)
	InsertOrg(ctx context.Context, o Org) error
	// Workspaces lists live workspaces, oldest first.
	Workspaces(ctx context.Context) ([]Workspace, error)
	// InsertWorkspace inserts the workspace, its KB and the KB's Home folder.
	InsertWorkspace(ctx context.Context, w Workspace) error
	// SetMode sets the org mode and bumps the org's revision; false when
	// there is no org row.
	SetMode(ctx context.Context, mode string) (bool, error)
	RenameWorkspace(ctx context.Context, id, name string) error
	// Registered reports whether this org has a registry row (a read of
	// instance.db).
	Registered(ctx context.Context) (bool, error)
	// StampWorkspaceTrash sets trash_unit_id on the live workspace; what it
	// holds is hidden through it (BEN-39).
	StampWorkspaceTrash(ctx context.Context, id, unitID string) error
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader does.
type Store interface {
	BrowserStore

	RootUser(ctx context.Context) (User, error)
	UserByUsername(ctx context.Context, fold string) (User, bool, error)
	Session(ctx context.Context, hash string) (SessionInfo, bool, error)
	// Orgs lists active registry rows, oldest first.
	Orgs(ctx context.Context) ([]RegistryOrg, error)
	// TrashedOrgs lists the organizations in the instance trash, newest
	// trash first. The registry keeps no trash order beyond the time, so
	// organizations trashed at the same moment list by id, newest created
	// first.
	TrashedOrgs(ctx context.Context) ([]TrashedOrg, error)
	// AuditEvents returns recorded events newest first, before the given ID (zero starts the log).
	AuditEvents(ctx context.Context, before int64, limit int) ([]AuditEvent, error)
	// OrgFile reads an org's row and workspaces from its file.
	OrgFile(ctx context.Context, id string) (Org, []Workspace, bool, error)
	// Token reads the access token with this hash, joined with its user,
	// revoked and deactivated ones included.
	Token(ctx context.Context, hash string) (TokenInfo, bool, error)
	// Tokens lists the user's tokens newest first, after the token `after`
	// ("" for the start), at most limit, and counts the active ones.
	Tokens(ctx context.Context, userID, after string, limit int) ([]AccessToken, int, error)

	UserByID(ctx context.Context, id string) (User, bool, error)
	// Users lists every account, oldest first.
	Users(ctx context.Context) ([]UserRow, error)
	// Grants lists the user's grants in active organizations.
	Grants(ctx context.Context, userID string) ([]Grant, error)
	// RootAccess resolves the instance's root_access setting (BEN-30).
	RootAccess(ctx context.Context) (bool, error)
	// OrgGrants lists every grant in an organization with its user's name,
	// deactivated users' too, root left out.
	OrgGrants(ctx context.Context, orgID string) ([]GrantRow, error)
	// Ancestry resolves resources' containers in org files.
	Ancestry() Ancestry
}
