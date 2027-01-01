package org

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Accounts and grants (FR-8, FR-10, AD-4). Root and the admins of any
// resource create users. An admin of an organization, workspace, project or
// KB grants Admin, Editor or Read-only on it or on anything inside it, never
// above their own role, and revokes. Grants live in instance.db; access
// reads them with the actor on every request.

// Command names.
const (
	CmdCreateUser = "org.CreateUser"
	CmdGrantRole  = "org.GrantRole"
	CmdRevokeRole = "org.RevokeRole"
)

// Audit kinds (FR-71).
const (
	AuditUserCreated = "user_created"
	AuditRoleGranted = "role_granted"
	AuditRoleRevoked = "role_revoked"
)

// Username limits: 1 to MaxUsernameLen letters, digits, ".", "_" or "-".
const MaxUsernameLen = 40

// Grantable resource kinds.
const (
	ResourceOrg       = "org"
	ResourceWorkspace = "workspace"
	ResourceProject   = "project"
	ResourceKB        = "kb"
)

// Grant is one role a user holds on a resource (access.Grant).
type Grant = access.Grant

// ResourceRef names one resource in an organization (access.Ref).
type ResourceRef = access.Ref

// Ancestry resolves a resource's containers in its org file (access.Ancestry).
type Ancestry = access.Ancestry

// ParseRole reads a grantable role: admin, editor or read_only.
func ParseRole(s string) (access.Role, bool) { return access.ParseRole(s) }

// GrantRow is a stored grant with its user's name.
type GrantRow struct {
	UserID    string
	Username  string
	OrgID     string
	Kind      string
	ID        string
	Role      string
	GrantedBy string
	CreatedAt time.Time
	// Deactivated: the user's account is deactivated.
	Deactivated bool
}

// UserRow is one account as the users list shows it.
type UserRow struct {
	ID          string
	Username    string
	Root        bool
	Deactivated bool
	CreatesOrgs bool
	CreatedAt   time.Time
	// CreatedBy is the user id of the account's creator; "" when unknown.
	CreatedBy string
	// HasRole is true when the user holds a grant in an active organization.
	HasRole bool
}

// GrantPort is the instance.db storage of accounts and grants, bound to one
// write transaction.
type GrantPort interface {
	// InsertUser inserts an account created by createdBy; a taken folded
	// username is `conflict`.
	InsertUser(ctx context.Context, u User, fold, createdBy string, at time.Time) error
	// Grant reads the user's grant on a resource.
	Grant(ctx context.Context, userID, kind, id string) (GrantRow, bool, error)
	// PutGrant inserts or replaces the user's grant on its resource.
	PutGrant(ctx context.Context, g GrantRow) error
	// DeleteGrant removes the user's grant on a resource.
	DeleteGrant(ctx context.Context, userID, kind, id string) error
	// ResourceExists reports whether a live resource of kind exists in the
	// org (a read of the org file).
	ResourceExists(ctx context.Context, orgID, kind, id string) (bool, error)
}

func grantPort(tx pipeline.Tx) GrantPort { return tx.Port(PortInstance).(GrantPort) }

func init() {
	// Root and admins create users (FR-8); KindAccounts resolves to Admin
	// for root and for an admin of any resource.
	pipeline.Register(CmdCreateUser, access.RoleAdmin, createUser)
	// Members are an Admin action (AD-4); the ceiling is checked against
	// the grantor's own role on the resource.
	pipeline.Register(CmdGrantRole, access.RoleAdmin, grantRole)
	pipeline.Register(CmdRevokeRole, access.RoleAdmin, revokeRole)
}

// cleanUsername trims a username and checks it; fold is the form usernames
// are unique by.
func cleanUsername(s string) (name, fold string, err error) {
	name = strings.TrimSpace(s)
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "", "", shared.Invalid("username_empty", "username is empty")
	case n > MaxUsernameLen:
		return "", "", shared.Invalid("username_long", "username is over %d characters", MaxUsernameLen)
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '.' && r != '_' && r != '-' {
			return "", "", shared.Invalid("username_chars", "username may use only letters, digits, '.', '_' and '-'")
		}
	}
	return name, foldName(name), nil
}

// ---- org.CreateUser ---------------------------------------------------------

// CreateUser creates an account with an initial password and no roles
// (FR-8). The password never enters the payload: the adapter hashes it with
// PrepareNewPassword first. It is idempotent by UserID (AD-13).
type CreateUser struct {
	instanceCmd
	freshActor
	UserID   string `json:"userId"`
	Username string `json:"username"`

	created bool
}

func (c *CreateUser) Target() access.Target { return access.Target{Kind: access.KindAccounts} }
func (c *CreateUser) Action() string        { return CmdCreateUser }
func (c *CreateUser) UserOnly()             {}
func (c *CreateUser) Audit() string {
	if !c.created {
		return ""
	}
	return AuditUserCreated
}
func (c *CreateUser) AuditDetails() map[string]any {
	return map[string]any{"userId": c.UserID, "username": strings.TrimSpace(c.Username)}
}

// UserResult is a created (or already existing) account.
type UserResult struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

func createUser(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateUser) (any, error) {
	if !shared.IsUUIDv7(c.UserID) {
		return nil, shared.Invalid("user_id", "userId must be a lowercase UUIDv7")
	}
	name, fold, err := cleanUsername(c.Username)
	if err != nil {
		return nil, err
	}
	p := instancePort(tx)
	if u, found, err := p.UserByID(ctx, c.UserID); err != nil {
		return nil, err
	} else if found {
		if u.Root || foldName(u.Username) != fold {
			return nil, pipeline.Errorf(pipeline.CodeConflict, "that userId is already used").
				WithDetails(map[string]any{"reason": "user_id_taken"})
		}
		return UserResult{ID: u.ID, Username: u.Username}, nil
	}
	if _, taken, err := p.UserByUsername(ctx, fold); err != nil {
		return nil, err
	} else if taken {
		return nil, usernameTaken()
	}
	hash, err := preparedHash(ctx)
	if err != nil {
		return nil, err
	}
	if err := grantPort(tx).InsertUser(ctx, User{ID: c.UserID, Username: name, PasswordHash: hash}, fold, a.UserID, now()); err != nil {
		return nil, err
	}
	c.created = true
	return UserResult{ID: c.UserID, Username: name}, nil
}

func usernameTaken() error {
	return pipeline.Errorf(pipeline.CodeConflict, "that username is taken").
		WithDetails(map[string]any{"reason": "username_taken"})
}

// UsernameTaken is the conflict a store reports when the unique index
// refuses a username.
func UsernameTaken() error { return usernameTaken() }

// ---- org.GrantRole and org.RevokeRole ---------------------------------------

// roleCmd is what granting and revoking share: the user and the resource,
// in an organization. Target is the resource itself, so Dispatch requires
// Admin on it (or above it).
type roleCmd struct {
	instanceCmd
	freshActor
	OrgID        string `json:"orgId"`
	UserID       string `json:"userId"`
	ResourceKind string `json:"resourceKind"`
	ResourceID   string `json:"resourceId"`

	changed bool
}

func (c *roleCmd) Target() access.Target {
	kind, id := c.ResourceKind, c.ResourceID
	switch kind {
	case ResourceOrg, ResourceWorkspace, ResourceProject, ResourceKB:
	default:
		kind = "resource"
	}
	if !shared.IsUUIDv7(id) {
		id = ""
	}
	if kind == ResourceOrg {
		id = c.OrgID
	}
	return access.Target{Kind: kind, ID: id, OrgID: c.OrgID}
}
func (c *roleCmd) UserOnly() {}

// check validates the ids and the resource, which must be live in an active
// organization. A missing resource is `not_found`.
func (c *roleCmd) check(ctx context.Context, tx pipeline.Tx) (User, error) {
	if !shared.IsUUIDv7(c.OrgID) {
		return User{}, shared.Invalid("org_id", "orgId must be a lowercase UUIDv7")
	}
	if !shared.IsUUIDv7(c.UserID) {
		return User{}, shared.Invalid("user_id", "userId must be a lowercase UUIDv7")
	}
	switch c.ResourceKind {
	case ResourceOrg:
		if c.ResourceID != "" && c.ResourceID != c.OrgID {
			return User{}, shared.Invalid("resource_id", "an organization grant names the organization")
		}
		c.ResourceID = c.OrgID
	case ResourceWorkspace, ResourceProject, ResourceKB:
		if !shared.IsUUIDv7(c.ResourceID) {
			return User{}, shared.Invalid("resource_id", "resourceId must be a lowercase UUIDv7")
		}
	default:
		return User{}, pipeline.Errorf(pipeline.CodeValidation, "resourceKind must be org, workspace, project or kb").
			WithDetails(map[string]any{"reason": "resource_kind", "valid": []string{ResourceOrg, ResourceWorkspace, ResourceProject, ResourceKB}})
	}
	p := instancePort(tx)
	reg, ok, err := p.RegistryOrg(ctx, c.OrgID)
	if err != nil {
		return User{}, err
	}
	if !ok || reg.Status != "active" {
		return User{}, shared.NotFound("organization")
	}
	if c.ResourceKind != ResourceOrg {
		live, err := grantPort(tx).ResourceExists(ctx, c.OrgID, c.ResourceKind, c.ResourceID)
		if err != nil {
			return User{}, err
		}
		if !live {
			return User{}, shared.NotFound(c.ResourceKind)
		}
	}
	u, found, err := p.UserByID(ctx, c.UserID)
	if err != nil {
		return User{}, err
	}
	// Root holds no grants: it is never a member (FR-12).
	if !found || u.Root {
		return User{}, shared.NotFound("user")
	}
	return u, nil
}

// GrantRole gives a user a role on a resource, replacing their earlier role
// on that same resource. The grantor needs Admin there and cannot grant
// above their own role (FR-10). Granting a role the user already holds
// changes nothing.
type GrantRole struct {
	roleCmd
	Role string `json:"role"`

	previous string
}

func (c *GrantRole) Action() string { return CmdGrantRole }
func (c *GrantRole) Audit() string {
	if !c.changed {
		return ""
	}
	return AuditRoleGranted
}
func (c *GrantRole) AuditDetails() map[string]any {
	d := map[string]any{"userId": c.UserID, "orgId": c.OrgID, "resourceKind": c.ResourceKind, "resourceId": c.ResourceID, "role": c.Role}
	if c.previous != "" {
		d["previousRole"] = c.previous
	}
	return d
}

// GrantResult is a grant as granted or revoked.
type GrantResult struct {
	UserID       string `json:"userId"`
	OrgID        string `json:"orgId"`
	ResourceKind string `json:"resourceKind"`
	ResourceID   string `json:"resourceId"`
	Role         string `json:"role,omitempty"`
	Changed      bool   `json:"changed"`
}

func grantRole(ctx context.Context, tx pipeline.Tx, a access.Actor, c *GrantRole) (any, error) {
	role, ok := ParseRole(c.Role)
	if !ok {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "role must be admin, editor or read_only").
			WithDetails(map[string]any{"reason": "role", "valid": []string{"admin", "editor", "read_only"}})
	}
	u, err := c.check(ctx, tx)
	if err != nil {
		return nil, err
	}
	// A deactivated account cannot sign in, so it is granted nothing. What it
	// holds can be revoked.
	if u.Deactivated {
		return nil, shared.NotFound("user")
	}
	if !access.CanGrant(a, c.Target(), role) {
		return nil, pipeline.Errorf(pipeline.CodeForbidden, "cannot grant a role above your own")
	}
	g := grantPort(tx)
	old, found, err := g.Grant(ctx, c.UserID, c.ResourceKind, c.ResourceID)
	if err != nil {
		return nil, err
	}
	res := GrantResult{UserID: c.UserID, OrgID: c.OrgID, ResourceKind: c.ResourceKind, ResourceID: c.ResourceID, Role: c.Role}
	if found && old.Role == c.Role {
		return res, nil
	}
	if found {
		c.previous = old.Role
	}
	if err := g.PutGrant(ctx, GrantRow{
		UserID: c.UserID, OrgID: c.OrgID, Kind: c.ResourceKind, ID: c.ResourceID,
		Role: c.Role, GrantedBy: a.UserID, CreatedAt: now(),
	}); err != nil {
		return nil, err
	}
	c.changed, res.Changed = true, true
	return res, nil
}

// RevokeRole removes a user's grant on a resource; it applies from the
// user's next request, their agents' included (FR-10). Revoking a grant that
// does not exist changes nothing. The revoker needs Admin on the resource and
// cannot revoke a role above their own.
type RevokeRole struct {
	roleCmd

	role string
}

func (c *RevokeRole) Action() string { return CmdRevokeRole }
func (c *RevokeRole) Audit() string {
	if !c.changed {
		return ""
	}
	return AuditRoleRevoked
}
func (c *RevokeRole) AuditDetails() map[string]any {
	return map[string]any{"userId": c.UserID, "orgId": c.OrgID, "resourceKind": c.ResourceKind, "resourceId": c.ResourceID, "role": c.role}
}

func revokeRole(ctx context.Context, tx pipeline.Tx, a access.Actor, c *RevokeRole) (any, error) {
	if _, err := c.check(ctx, tx); err != nil {
		return nil, err
	}
	g := grantPort(tx)
	old, found, err := g.Grant(ctx, c.UserID, c.ResourceKind, c.ResourceID)
	if err != nil {
		return nil, err
	}
	res := GrantResult{UserID: c.UserID, OrgID: c.OrgID, ResourceKind: c.ResourceKind, ResourceID: c.ResourceID}
	if !found {
		return res, nil
	}
	role, _ := ParseRole(old.Role)
	if !access.CanGrant(a, c.Target(), role) {
		return nil, pipeline.Errorf(pipeline.CodeForbidden, "cannot revoke a role above your own")
	}
	if err := g.DeleteGrant(ctx, c.UserID, c.ResourceKind, c.ResourceID); err != nil {
		return nil, err
	}
	c.role, c.changed, res.Changed = old.Role, true, true
	return res, nil
}

// ---- reads ------------------------------------------------------------------

// UserSummary is an account in the users list and member pickers.
type UserSummary struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Root        bool   `json:"root,omitempty"`
	You         bool   `json:"you,omitempty"`
	Deactivated bool   `json:"deactivated,omitempty"`
	// NoAccess marks an account with no role anywhere yet (EXPERIENCE
	// Instance › Users: "No access yet").
	NoAccess bool `json:"noAccess,omitempty"`
	// CreatesOrgs marks a holder of the create-organization permission
	// (FR-11); root always holds it.
	CreatesOrgs bool `json:"createsOrgs,omitempty"`
	// CanManage tells the client to offer a password reset and to deactivate
	// or activate the account: org.ResetPassword and org.SetUserActive would
	// accept it from this actor (FR-9).
	CanManage bool      `json:"canManage,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Users lists accounts, oldest first, for the users list and the member
// pickers. Root sees every account, its own row included (FR-12). A non-root
// admin sees only the people who hold a live grant on a resource they
// administer, which never lies outside their organizations, and the accounts
// they created themselves (owner decision 2026-12-04). Anyone else is
// `forbidden`.
func (r *Reader) Users(ctx context.Context, a access.Actor) ([]UserSummary, error) {
	if a.IsAnonymous() {
		return nil, pipeline.Errorf(pipeline.CodeUnauthenticated, "listing users needs a signed-in user")
	}
	if a.Kind != access.KindUser || !access.ManagesAccounts(a) {
		return nil, pipeline.Errorf(pipeline.CodeForbidden, "only root and admins see the users list")
	}
	rows, err := r.store.Users(ctx)
	if err != nil {
		return nil, err
	}
	var shown map[string]bool
	if !a.Root {
		if shown, err = r.administeredUsers(ctx, a); err != nil {
			return nil, err
		}
	}
	out := []UserSummary{}
	for _, u := range rows {
		if !a.Root && (u.Root || (!shown[u.ID] && u.CreatedBy != a.UserID && u.ID != a.UserID)) {
			continue
		}
		canManage := u.ID != a.UserID && (a.Root || !(u.Root || u.CreatesOrgs))
		if canManage && !a.Root {
			grants, err := r.store.Grants(ctx, u.ID)
			if err != nil {
				return nil, err
			}
			canManage = grantsInScope(a, grants, u.CreatedBy)
		}
		out = append(out, UserSummary{
			ID: u.ID, Username: u.Username, Root: u.Root, You: u.ID == a.UserID,
			Deactivated: u.Deactivated, NoAccess: !u.Root && !u.HasRole, CreatesOrgs: u.Root || u.CreatesOrgs,
			CanManage: canManage, CreatedAt: u.CreatedAt,
		})
	}
	return out, nil
}

// administeredUsers is the set of users holding a live grant on a resource
// the actor administers (Admin on it or above it).
func (r *Reader) administeredUsers(ctx context.Context, a access.Actor) (map[string]bool, error) {
	orgs := map[string]bool{}
	for _, g := range a.LiveGrants() {
		if g.Role == access.RoleAdmin {
			orgs[g.OrgID] = true
		}
	}
	shown := map[string]bool{}
	anc := r.store.Ancestry()
	for orgID := range orgs {
		rows, err := r.store.OrgGrants(ctx, orgID)
		if err != nil {
			return nil, err
		}
		for _, g := range rows {
			if shown[g.UserID] {
				continue
			}
			if g.Kind != ResourceOrg {
				refs, found, err := anc.Containers(orgID, g.Kind, g.ID)
				if err != nil {
					return nil, err
				}
				if !found || !slices.Contains(refs, ResourceRef{Kind: g.Kind, ID: g.ID}) {
					continue // a grant on a trashed or missing resource
				}
			}
			if access.RoleOn(a, access.Target{Kind: g.Kind, ID: g.ID, OrgID: orgID}) >= access.RoleAdmin {
				shown[g.UserID] = true
			}
		}
	}
	return shown, nil
}

// MemberJSON is one grant on a resource, as the Members screen lists it.
type MemberJSON struct {
	UserID       string `json:"userId"`
	Username     string `json:"username"`
	ResourceKind string `json:"resourceKind"`
	ResourceID   string `json:"resourceId"`
	Role         string `json:"role"`
	// Inherited is true for a grant on a container above the resource:
	// shown, but revoked at its own level.
	Inherited bool `json:"inherited,omitempty"`
	// Deactivated: the account can't be used; the role waits for it.
	Deactivated bool `json:"deactivated,omitempty"`
}

// Members lists the grants on a resource and on the containers above it
// (inherited), for a reader of the resource; false when they cannot read it
// (`not_found`). Root never appears (it holds no grants, FR-12).
func (r *Reader) Members(ctx context.Context, a access.Actor, orgID, kind, id string) ([]MemberJSON, bool, error) {
	switch kind {
	case ResourceOrg:
		id = orgID
	case ResourceWorkspace, ResourceProject, ResourceKB:
	default:
		return nil, false, nil
	}
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(id) {
		return nil, false, nil
	}
	t := access.Target{Kind: kind, ID: id, OrgID: orgID}
	if !access.CanRead(a, t) {
		return nil, false, nil
	}
	anc := r.store.Ancestry()
	refs := []ResourceRef{}
	if kind != ResourceOrg {
		var found bool
		var err error
		refs, found, err = anc.Containers(orgID, kind, id)
		if err != nil || !found {
			return nil, false, err
		}
		// A trashed project resolves without itself: it is gone.
		if !slices.Contains(refs, ResourceRef{Kind: kind, ID: id}) {
			return nil, false, nil
		}
	}
	rows, err := r.store.OrgGrants(ctx, orgID)
	if err != nil {
		return nil, false, err
	}
	out := []MemberJSON{}
	for _, g := range rows {
		own := g.Kind == kind && g.ID == id
		above := g.Kind == ResourceOrg || slices.Contains(refs, ResourceRef{Kind: g.Kind, ID: g.ID})
		if !own && !above {
			continue
		}
		out = append(out, MemberJSON{
			UserID: g.UserID, Username: g.Username, ResourceKind: g.Kind, ResourceID: g.ID,
			Role: g.Role, Inherited: !own, Deactivated: g.Deactivated,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Inherited != out[j].Inherited {
			return !out[i].Inherited
		}
		return strings.ToLower(out[i].Username) < strings.ToLower(out[j].Username)
	})
	return out, true, nil
}

// AccessJSON is what the actor may do in one organization, for the client
// to hide controls the server would refuse: their role on the organization
// and their grants inside it. A resource's role is the highest of the
// organization role and the grants on it and its containers.
type AccessJSON struct {
	Role   string      `json:"role"`
	Grants []GrantJSON `json:"grants"`
}

// GrantJSON is one of the actor's own grants.
type GrantJSON struct {
	ResourceKind string `json:"resourceKind"`
	ResourceID   string `json:"resourceId"`
	Role         string `json:"role"`
}

// Access returns the actor's roles in an organization they can see; false
// otherwise.
func (r *Reader) Access(ctx context.Context, a access.Actor, orgID string) (AccessJSON, bool, error) {
	if !shared.IsUUIDv7(orgID) || !access.Visible(a, orgTarget(orgID)) {
		return AccessJSON{}, false, nil
	}
	out := AccessJSON{Role: access.RoleOn(a, orgTarget(orgID)).String(), Grants: []GrantJSON{}}
	for _, g := range a.LiveGrants() {
		if g.OrgID != orgID || g.Kind == ResourceOrg {
			continue
		}
		out.Grants = append(out.Grants, GrantJSON{ResourceKind: g.Kind, ResourceID: g.ID, Role: g.Role.String()})
	}
	return out, true, nil
}

// ActorFor builds the actor of a signed-in user from their current grants,
// as a session or token does on each request. For jobs and tests.
func (r *Reader) ActorFor(ctx context.Context, userID string, kind access.ActorKind, client string) (access.Actor, error) {
	u, found, err := r.store.UserByID(ctx, userID)
	if err != nil {
		return access.Actor{}, err
	}
	if !found || u.Deactivated {
		return access.Anonymous(), nil
	}
	var a access.Actor
	if kind == access.KindAgent {
		a = access.AgentActor(u.ID, u.Username, client)
	} else {
		a = access.UserActor(u.ID)
		a.Name = u.Username
	}
	a.CreatesOrgs = u.Root || u.CreatesOrgs
	if u.Root {
		a.Root = true
		on, err := r.store.RootAccess(ctx)
		if err != nil {
			return access.Actor{}, err
		}
		if on {
			return a, nil
		}
		a.RootLimited = true
	}
	grants, err := r.store.Grants(ctx, u.ID)
	if err != nil {
		return access.Actor{}, err
	}
	return a.WithGrants(grants, r.store.Ancestry()), nil
}

// ManagesUsers reports whether the session's user may add users: root, or
// an admin of any resource (FR-8).
func (s SessionInfo) ManagesUsers() bool { return access.ManagesAccounts(s.Actor()) }
