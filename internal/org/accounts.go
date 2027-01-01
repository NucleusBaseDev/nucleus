package org

import (
	"context"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Passwords, deactivation and the create-organization permission (FR-9, FR-11). Passwords
// never enter a payload: the adapter takes them out, and CheckPassword and
// PrepareNewPassword do the argon2id work before Dispatch.

func init() {
	// Any signed-in user, on their own password; never an agent (UserOnly).
	pipeline.Register(CmdChangePassword, access.RoleNone, changePassword)
	// Root and admins (KindAccounts); the scope is checked in the handler.
	pipeline.Register(CmdResetPassword, access.RoleAdmin, resetPassword)
	pipeline.Register(CmdSetUserActive, access.RoleAdmin, setUserActive)
	pipeline.Register(CmdSetOrgCreator, access.RoleRoot, setOrgCreator)
}

type passwordCheck struct {
	userID string
	hash   string // the stored hash the password was verified against
	match  bool
}

// CheckPassword verifies a signed-in user's current password and returns ctx
// carrying the outcome for org.ChangePassword, and whether it matched. It
// always costs one argon2id derivation.
func (r *Reader) CheckPassword(ctx context.Context, userID, password string) (context.Context, bool, error) {
	u, found, err := r.store.UserByID(ctx, userID)
	if err != nil {
		return ctx, false, err
	}
	hash := u.PasswordHash
	if !found || hash == "" {
		hash = dummyHash()
	}
	match := VerifyPassword(password, hash) && found && u.PasswordHash != ""
	return context.WithValue(ctx, currentPasswordKey, passwordCheck{userID: userID, hash: u.PasswordHash, match: match}), match, nil
}

func wrongPassword() error {
	return shared.Invalid("current_password", "the current password is wrong")
}

// ---- org.ChangePassword -----------------------------------------------------

// ChangePassword sets the actor's own password after CheckPassword verified
// the current one and PrepareNewPassword hashed the new one. It ends the
// user's other sessions and forgets their other browsers; the current session
// and access tokens keep working (owner decision 2026-12-10). SessionHash and
// BrowserHash ("" when this browser isn't remembered) are set by the adapter.
type ChangePassword struct {
	instanceCmd
	freshActor
	SessionHash string `json:"sessionHash"`
	BrowserHash string `json:"browserHash"`

	userID string
	ended  int64
}

func (c *ChangePassword) Action() string  { return CmdChangePassword }
func (c *ChangePassword) UserOnly()       {}
func (c *ChangePassword) NoStoredResult() {}
func (c *ChangePassword) Audit() string   { return AuditPasswordChanged }
func (c *ChangePassword) AuditDetails() map[string]any {
	return map[string]any{"userId": c.userID, "sessionsEnded": c.ended}
}

// PasswordResult is a changed or reset password: whose, and how many of
// their sessions ended.
type PasswordResult struct {
	UserID        string `json:"userId"`
	SessionsEnded int64  `json:"sessionsEnded"`
}

func changePassword(ctx context.Context, tx pipeline.Tx, a access.Actor, c *ChangePassword) (any, error) {
	if !validSessionHash(c.SessionHash) {
		return nil, shared.Invalid("session", "missing session")
	}
	if err := checkBrowserHash(c.BrowserHash); err != nil {
		return nil, err
	}
	check, ok := ctx.Value(currentPasswordKey).(passwordCheck)
	if !ok || check.userID != a.UserID {
		return nil, pipeline.Errorf(pipeline.CodeUnavailable, "password was not checked")
	}
	p := instancePort(tx)
	u, found, err := p.UserByID(ctx, a.UserID)
	if err != nil {
		return nil, err
	}
	// The verified hash must still be the user's (no change since the check).
	if !found || !check.match || u.PasswordHash != check.hash {
		return nil, wrongPassword()
	}
	hash, err := preparedHash(ctx)
	if err != nil {
		return nil, err
	}
	if err := p.SetPasswordHash(ctx, u.ID, hash); err != nil {
		return nil, err
	}
	n, err := p.DeleteUserSessions(ctx, u.ID, c.SessionHash)
	if err != nil {
		return nil, err
	}
	if err := p.DeleteUserBrowsers(ctx, u.ID, c.BrowserHash); err != nil {
		return nil, err
	}
	c.userID, c.ended = u.ID, n
	return PasswordResult{UserID: u.ID, SessionsEnded: n}, nil
}

// ---- org.ResetPassword ------------------------------------------------------

// ResetPassword sets another user's password, ends all their sessions and
// forgets all their browsers; their access tokens keep working (owner decision 2026-12-10). Root resets
// anyone but itself. An admin resets only a user every one of whose grants
// lies where the admin is Admin, or a user without grants they created
// themselves, and never a holder of the create-organization permission: a
// reset must not hand the admin access they do not already administer
// (owner decision 2026-12-10). Anyone else is `not_found`.
type ResetPassword struct {
	instanceCmd
	freshActor
	UserID string `json:"userId"`

	ended int64
}

func (c *ResetPassword) Target() access.Target { return access.Target{Kind: access.KindAccounts} }
func (c *ResetPassword) Action() string        { return CmdResetPassword }
func (c *ResetPassword) UserOnly()             {}
func (c *ResetPassword) NoStoredResult()       {}
func (c *ResetPassword) Audit() string         { return AuditPasswordReset }
func (c *ResetPassword) AuditDetails() map[string]any {
	return map[string]any{"userId": c.UserID, "sessionsEnded": c.ended}
}

func resetPassword(ctx context.Context, tx pipeline.Tx, a access.Actor, c *ResetPassword) (any, error) {
	p := instancePort(tx)
	u, err := managedUser(ctx, p, a, c.UserID, "change your own password with the current one")
	if err != nil {
		return nil, err
	}
	hash, err := preparedHash(ctx)
	if err != nil {
		return nil, err
	}
	if err := p.SetPasswordHash(ctx, u.ID, hash); err != nil {
		return nil, err
	}
	n, err := p.DeleteUserSessions(ctx, u.ID, "")
	if err != nil {
		return nil, err
	}
	if err := p.DeleteUserBrowsers(ctx, u.ID, ""); err != nil {
		return nil, err
	}
	c.ended = n
	return PasswordResult{UserID: u.ID, SessionsEnded: n}, nil
}

// managedUser is the other user whose account a may manage: reset the
// password, deactivate and activate. Root manages anyone but itself; for an
// admin, see ResetPassword. Anyone else is `not_found`, and oneself is refused
// with self as the message.
func managedUser(ctx context.Context, p InstancePort, a access.Actor, userID, self string) (User, error) {
	if !shared.IsUUIDv7(userID) && userID != RootUserID {
		return User{}, shared.Invalid("user_id", "userId must be a lowercase UUIDv7")
	}
	if userID == a.UserID {
		return User{}, shared.Invalid("self", "%s", self)
	}
	u, found, err := p.UserByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	if !found {
		return User{}, shared.NotFound("user")
	}
	if !a.Root {
		ok, err := manageInScope(ctx, p, a, u)
		if err != nil {
			return User{}, err
		}
		if !ok {
			return User{}, shared.NotFound("user")
		}
	}
	return u, nil
}

// manageInScope reports whether a non-root admin may manage u's account.
func manageInScope(ctx context.Context, p InstancePort, a access.Actor, u User) (bool, error) {
	if u.Root || u.CreatesOrgs {
		return false, nil
	}
	grants, err := p.UserGrants(ctx, u.ID)
	if err != nil {
		return false, err
	}
	return grantsInScope(a, grants, u.CreatedBy), nil
}

// grantsInScope reports whether every grant lies where the actor is Admin;
// without grants, whether the actor created the account.
func grantsInScope(a access.Actor, grants []Grant, createdBy string) bool {
	if len(grants) == 0 {
		return createdBy == a.UserID
	}
	for _, g := range grants {
		if access.RoleOn(a, access.Target{Kind: g.Kind, ID: g.ID, OrgID: g.OrgID}) < access.RoleAdmin {
			return false
		}
	}
	return true
}

// ---- org.SetUserActive ------------------------------------------------------

// SetUserActive deactivates another user's account, or activates it again
// (FR-9). Who may is the same as for ResetPassword. Nobody deactivates
// themselves, and only root manages a root account, so one root user always
// stays: the actor is read again in the transaction, and a deactivated one no
// longer acts.
//
// Deactivating ends all their sessions, revokes their access tokens for good
// and forgets all their browsers. Their roles, and everything that names them,
// stay. Activating lets them sign in again, with new sessions and new tokens.
// Setting what is already set changes nothing.
type SetUserActive struct {
	instanceCmd
	freshActor
	UserID string `json:"userId"`
	Active *bool  `json:"active"`

	done UserActiveResult
}

func (c *SetUserActive) Target() access.Target { return access.Target{Kind: access.KindAccounts} }
func (c *SetUserActive) Action() string        { return CmdSetUserActive }
func (c *SetUserActive) UserOnly()             {}
func (c *SetUserActive) Audit() string {
	switch {
	case !c.done.Changed:
		return ""
	case c.done.Active:
		return AuditUserActivated
	}
	return AuditUserDeactivated
}
func (c *SetUserActive) AuditDetails() map[string]any {
	d := map[string]any{"userId": c.UserID}
	if !c.done.Active {
		d["sessionsEnded"], d["tokensRevoked"] = c.done.SessionsEnded, c.done.TokensRevoked
	}
	return d
}

// UserActiveResult is a user's account as set, and what deactivating it ended.
type UserActiveResult struct {
	UserID        string `json:"userId"`
	Active        bool   `json:"active"`
	Changed       bool   `json:"changed"`
	SessionsEnded int64  `json:"sessionsEnded"`
	TokensRevoked int64  `json:"tokensRevoked"`
}

func setUserActive(ctx context.Context, tx pipeline.Tx, a access.Actor, c *SetUserActive) (any, error) {
	if c.Active == nil {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "active must be a boolean")
	}
	p := instancePort(tx)
	u, err := managedUser(ctx, p, a, c.UserID, "you can't deactivate or activate your own account")
	if err != nil {
		return nil, err
	}
	res := UserActiveResult{UserID: u.ID, Active: *c.Active}
	if u.Deactivated != *c.Active {
		return res, nil
	}
	if *c.Active {
		err = p.SetUserDeactivated(ctx, u.ID, nil)
	} else {
		err = deactivate(ctx, p, u.ID, &res)
	}
	if err != nil {
		return nil, err
	}
	res.Changed = true
	c.done = res
	return res, nil
}

// deactivate closes the account and everything that could still use it, and
// counts in res what it ended.
func deactivate(ctx context.Context, p InstancePort, userID string, res *UserActiveResult) error {
	at := now()
	if err := p.SetUserDeactivated(ctx, userID, &at); err != nil {
		return err
	}
	var err error
	if res.SessionsEnded, err = p.DeleteUserSessions(ctx, userID, ""); err != nil {
		return err
	}
	if res.TokensRevoked, err = p.RevokeUserTokens(ctx, userID, at); err != nil {
		return err
	}
	return p.DeleteUserBrowsers(ctx, userID, "")
}

// ---- org.SetOrgCreator ------------------------------------------------------

// SetOrgCreator grants or revokes a user's create-organization permission
// (FR-11). Only root may; root itself always holds it. It applies from the
// user's next request. Setting what is already set changes nothing.
type SetOrgCreator struct {
	instanceCmd
	freshActor
	UserID  string `json:"userId"`
	Allowed *bool  `json:"allowed"`

	changed bool
}

func (c *SetOrgCreator) Target() access.Target { return access.Target{Kind: access.KindAccounts} }
func (c *SetOrgCreator) Action() string        { return CmdSetOrgCreator }
func (c *SetOrgCreator) UserOnly()             {}
func (c *SetOrgCreator) Audit() string {
	switch {
	case !c.changed:
		return ""
	case *c.Allowed:
		return AuditOrgCreatorGranted
	}
	return AuditOrgCreatorRevoked
}
func (c *SetOrgCreator) AuditDetails() map[string]any { return map[string]any{"userId": c.UserID} }

// OrgCreatorResult is a user's create-organization permission as set.
type OrgCreatorResult struct {
	UserID  string `json:"userId"`
	Allowed bool   `json:"allowed"`
	Changed bool   `json:"changed"`
}

func setOrgCreator(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetOrgCreator) (any, error) {
	if c.Allowed == nil {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "allowed must be a boolean")
	}
	if c.UserID == RootUserID {
		return nil, shared.Invalid("root", "root always may create organizations")
	}
	if !shared.IsUUIDv7(c.UserID) {
		return nil, shared.Invalid("user_id", "userId must be a lowercase UUIDv7")
	}
	p := instancePort(tx)
	u, found, err := p.UserByID(ctx, c.UserID)
	if err != nil {
		return nil, err
	}
	if !found || u.Root {
		return nil, shared.NotFound("user")
	}
	res := OrgCreatorResult{UserID: u.ID, Allowed: *c.Allowed}
	if u.CreatesOrgs == *c.Allowed {
		return res, nil
	}
	if err := p.SetCreatesOrgs(ctx, u.ID, *c.Allowed); err != nil {
		return nil, err
	}
	c.changed, res.Changed = true, true
	return res, nil
}

// ---- org.RecordRootAccess ---------------------------------------------------

// RecordRootAccess is the audit record of root entering an organization
// where it holds no role (FR-12, AD-5): one per credential, organization and
// UTC day. It is dispatched by the adapters only (RootTrail), before the
// request's response, and stores no result. An organization that is not
// active is not recorded.
type RecordRootAccess struct {
	instanceCmd
	OrgID string `json:"orgId"`
	// Credential names the session or token without its secret.
	Credential string `json:"credential"`
	// Via is "session" or "token".
	Via string `json:"via"`

	recorded bool
}

func (c *RecordRootAccess) Action() string  { return CmdRecordRootAccess }
func (c *RecordRootAccess) NoStoredResult() {}
func (c *RecordRootAccess) Audit() string {
	if !c.recorded {
		return ""
	}
	return AuditRootOrgAccess
}
func (c *RecordRootAccess) AuditDetails() map[string]any {
	return map[string]any{"orgId": c.OrgID, "via": c.Via, "credential": c.Credential}
}

func recordRootAccess(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RecordRootAccess) (any, error) {
	if !shared.IsUUIDv7(c.OrgID) || c.Credential == "" || (c.Via != "session" && c.Via != "token") {
		return nil, shared.Invalid("root_access", "orgId, credential and via are required")
	}
	p := instancePort(tx)
	reg, ok, err := p.RegistryOrg(ctx, c.OrgID)
	if err != nil {
		return nil, err
	}
	if !ok || reg.Status != "active" {
		return rootAccessResult{}, nil
	}
	day := now().Format("2006-01-02")
	if c.recorded, err = p.RecordRootAccessDay(ctx, c.Via+":"+c.Credential, c.OrgID, day); err != nil {
		return nil, err
	}
	return rootAccessResult{Live: true}, nil
}

// rootAccessResult tells RootTrail whether the organization was live, so a
// record is remembered only once it is stored.
type rootAccessResult struct {
	Live bool `json:"live"`
}

func init() { pipeline.Register(CmdRecordRootAccess, access.RoleRoot, recordRootAccess) }

// credentialName is how a session appears in root-access records: a short
// digest of its stored hash, never the hash itself.
func credentialName(sessionHash string) string {
	return strings.TrimPrefix(secretDigest(sessionHash), "sha256:")[:16]
}
