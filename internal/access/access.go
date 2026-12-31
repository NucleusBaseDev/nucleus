// Package access resolves permissions (AD-4, AD-5). It is the only place that
// decides whether an actor may perform an action on a target.
//
// Roles come from grants (instance.db), loaded with the actor on every
// request and never cached across requests. A grant on an organization,
// workspace, project or KB covers everything inside it; the highest grant on
// the target or an ancestor wins, and grants only add access.
package access

import (
	"slices"
	"sync"
)

// Role is the role an actor holds on a resource, or the minimum role an
// action requires. Roles are ordered: None < ReadOnly < Editor < Admin < Root.
type Role int

const (
	// RolePublic is only ever a minimum role: actions an anonymous actor may
	// perform (sign-in and root setup, which have no session yet).
	RolePublic Role = iota - 1
	// RoleNone as a minimum role: any signed-in actor, no grant needed.
	RoleNone
	RoleReadOnly
	RoleEditor
	RoleAdmin
	// RoleRoot is only ever a minimum role: actions only root may perform.
	RoleRoot
)

// ParseRole reads a grantable role's registry spelling: admin, editor or
// read_only. Anything else is false.
func ParseRole(s string) (Role, bool) {
	switch s {
	case "admin":
		return RoleAdmin, true
	case "editor":
		return RoleEditor, true
	case "read_only":
		return RoleReadOnly, true
	}
	return RoleNone, false
}

// String returns the registry spelling of the role.
func (r Role) String() string {
	switch r {
	case RoleReadOnly:
		return "read_only"
	case RoleEditor:
		return "editor"
	case RoleAdmin:
		return "admin"
	case RoleRoot:
		return "root"
	case RolePublic:
		return "public"
	default:
		return "none"
	}
}

// ActorKind tells users (session cookie) from agents (access token), AD-14.
type ActorKind string

const (
	KindUser      ActorKind = "user"
	KindAgent     ActorKind = "agent"
	KindAnonymous ActorKind = "anonymous"
)

// Actor is who performs a request. It is built per request, never cached
// across requests (AD-4).
type Actor struct {
	UserID string
	Kind   ActorKind
	// Root is true for the instance root user (AD-5).
	Root bool
	// RootLimited is true for root while the root_access setting is off:
	// root keeps instance administration (accounts, organizations,
	// instance settings) but holds no role in organizations beyond its
	// grants.
	RootLimited bool
	// CreatesOrgs is true for a user root granted the create-organization
	// permission (FR-11). Root always may.
	CreatesOrgs bool
	// Name is the user's display name (the username in v0), for labels.
	Name string
	// Client is the agent's client name (MCP clientInfo, else the token
	// name); empty for users.
	Client string
	// Agent is the identifier an agent gave itself, such as "Claude Code on
	// MACHINE-A": it tells agents that share a token apart. It is a label the
	// caller reports about itself, never proof of anything, so no permission
	// may depend on it.
	Agent string

	// grants are the user's grants, read for this request. A pointer keeps
	// Actor comparable.
	grants *grantSet
}

// Grant is one role a user holds on a resource of an organization. Kind is
// "org", "workspace", "project" or "kb".
type Grant struct {
	OrgID string
	Kind  string
	ID    string
	Role  Role
}

// Ref names one resource in an organization.
type Ref struct {
	Kind string
	ID   string
}

// Ancestry finds the grant-bearing containers of a resource in its org file
// (AD-4 resource graph): the workspace, project or KB it is or lies in.
// found is false when the resource does not exist. Grants on trashed or
// missing containers never apply, so those are left out.
type Ancestry interface {
	Containers(orgID, kind, id string) (refs []Ref, found bool, err error)
}

// grantSet is the request's grants plus a per-request memo of container
// lookups (the memo never outlives the request's actor).
type grantSet struct {
	grants []Grant
	anc    Ancestry

	mu   sync.Mutex
	memo map[Target]containers
}

type containers struct {
	refs  []Ref
	found bool
}

// WithGrants returns the actor holding grants, resolving targets through
// anc. Build it per request (AD-4).
func (a Actor) WithGrants(grants []Grant, anc Ancestry) Actor {
	a.grants = &grantSet{grants: slices.Clone(grants), anc: anc}
	return a
}

// Grants returns the actor's grants.
func (a Actor) Grants() []Grant {
	if a.grants == nil {
		return nil
	}
	return slices.Clone(a.grants.grants)
}

// containersOf resolves target's containers once per request. A failed
// lookup grants nothing, is not remembered, and reports ok false.
func (g *grantSet) containersOf(t Target) containers {
	c, _ := g.lookup(t)
	return c
}

func (g *grantSet) lookup(t Target) (containers, bool) {
	g.mu.Lock()
	c, ok := g.memo[t]
	g.mu.Unlock()
	if ok {
		return c, true
	}
	if g.anc == nil {
		return containers{}, true
	}
	refs, found, err := g.anc.Containers(t.OrgID, t.Kind, t.ID)
	if err != nil {
		return containers{}, false
	}
	c = containers{refs: refs, found: found}
	g.mu.Lock()
	if g.memo == nil {
		g.memo = map[Target]containers{}
	}
	g.memo[t] = c
	g.mu.Unlock()
	return c, true
}

// Label is how the actor's changes are attributed: "User" for users and
// "User (Client)" for agents (AD-11, AD-18).
func (a Actor) Label() string {
	name := a.Name
	if name == "" {
		name = "Someone"
	}
	if a.Kind == KindAgent && a.Client != "" {
		return name + " (" + a.Client + ")"
	}
	return name
}

// AgentActor is a user acting through an access token from client (AD-14).
func AgentActor(userID, name, client string) Actor {
	return Actor{UserID: userID, Kind: KindAgent, Name: name, Client: client}
}

// Anonymous is the actor of a request without a session. It may perform only
// RolePublic actions.
func Anonymous() Actor { return Actor{Kind: KindAnonymous} }

// RootActor is the instance root user signed in with a session (AD-5: root
// access is on, so root is Admin everywhere).
func RootActor(userID string) Actor { return Actor{UserID: userID, Kind: KindUser, Root: true} }

// UserActor is a signed-in non-root user.
func UserActor(userID string) Actor { return Actor{UserID: userID, Kind: KindUser} }

// IsAnonymous reports whether the actor has no session or token.
func (a Actor) IsAnonymous() bool { return a.Kind == KindAnonymous || a.UserID == "" }

// KindAccounts is the target of user-account actions (create a user, list
// users): root and the admins of any resource administer accounts (FR-8).
const KindAccounts = "accounts"

// KindOrgCreation is the target of creating an organization: root and the
// holders of the create-organization permission are Admin on it (FR-11).
const KindOrgCreation = "org_creation"

// Target is the resource an action is authorized against.
type Target struct {
	// Kind is the resource kind: "instance", "accounts", "org", "workspace",
	// "project", "kb", "folder", "page", "issue", "comment".
	Kind string
	ID   string
	// OrgID is the organization the target lives in; empty for instance targets.
	OrgID string
}

// Action is a registered command or query name together with the minimum role
// the registry declares for it.
type Action struct {
	Name    string
	MinRole Role
}

// RoleOn returns the actor's role on the target: the highest grant on the
// target or an ancestor. Root is Admin everywhere (AD-5).
func RoleOn(actor Actor, t Target) Role {
	r, _ := roleOn(actor, t)
	return r
}

// roleOn is RoleOn; sure is false when a container lookup failed, so the
// answer may be lower than the actor's real role.
func roleOn(actor Actor, t Target) (Role, bool) {
	if actor.IsAnonymous() {
		return RoleNone, true
	}
	if actor.Root && (!actor.RootLimited || instanceAdmin(t.Kind)) {
		return RoleAdmin, true
	}
	if t.Kind == KindOrgCreation {
		if actor.CreatesOrgs {
			return RoleAdmin, true
		}
		return RoleReadOnly, true
	}
	g := actor.grants
	if t.Kind == KindAccounts {
		// Any admin of a live resource administers accounts; anyone else
		// may know they exist.
		if g != nil {
			for _, gr := range g.grants {
				if gr.Role == RoleAdmin && g.live(gr) {
					return RoleAdmin, true
				}
			}
		}
		return RoleReadOnly, true
	}
	if g == nil || len(g.grants) == 0 || t.OrgID == "" {
		return RoleNone, true
	}
	best := RoleNone
	deeper := false
	for _, gr := range g.grants {
		if gr.OrgID != t.OrgID {
			continue
		}
		if gr.Kind == "org" {
			best = max(best, gr.Role)
		} else {
			deeper = true
		}
	}
	if !deeper || best == RoleAdmin || t.Kind == "org" {
		return best, true
	}
	c, ok := g.lookup(t)
	if !c.found {
		return best, ok
	}
	for _, gr := range g.grants {
		if gr.OrgID != t.OrgID || gr.Kind == "org" || gr.Role <= best {
			continue
		}
		if slices.Contains(c.refs, Ref{Kind: gr.Kind, ID: gr.ID}) {
			best = gr.Role
		}
	}
	return best, true
}

// instanceAdmin reports whether a target kind is instance administration,
// which root keeps while root access is off.
func instanceAdmin(kind string) bool {
	return kind == "instance" || kind == KindAccounts || kind == KindOrgCreation
}

// ReadDecided is CanRead plus whether the answer is certain: sure is false
// when a lookup failed, so a caller must not remember a refusal.
func ReadDecided(actor Actor, t Target) (readable, sure bool) {
	if actor.IsAnonymous() {
		return false, true
	}
	r, sure := roleOn(actor, t)
	return r >= RoleReadOnly, sure
}

// Visible reports whether the actor may know the container exists (AD-4):
// it holds a role on it or on any container inside it. A visible container
// exposes its name, never its content or members.
func Visible(actor Actor, t Target) bool {
	if CanRead(actor, t) {
		return true
	}
	// Root administers every organization (deleting it, FR-20) even while
	// root access is off; it sees the organization, not what is inside.
	if actor.Root && t.Kind == "org" && !actor.IsAnonymous() {
		return true
	}
	g := actor.grants
	if actor.IsAnonymous() || g == nil || t.OrgID == "" {
		return false
	}
	for _, gr := range g.grants {
		// Only a grant on a live resource reveals its containers.
		if gr.OrgID != t.OrgID || !g.live(gr) {
			continue
		}
		if t.Kind == "org" {
			return true
		}
		if gr.Kind == "org" {
			continue
		}
		c := g.containersOf(Target{Kind: gr.Kind, ID: gr.ID, OrgID: gr.OrgID})
		if slices.Contains(c.refs, Ref{Kind: t.Kind, ID: t.ID}) {
			return true
		}
	}
	return false
}

// live reports whether a grant's resource exists and is not trashed. An org
// grant is read only for an active organization, so it is live; any other
// grant is live when its resource is found and is one of its own containers
// (a trashed project resolves without itself).
func (g *grantSet) live(gr Grant) bool {
	if gr.Kind == "org" {
		return true
	}
	c := g.containersOf(Target{Kind: gr.Kind, ID: gr.ID, OrgID: gr.OrgID})
	return c.found && slices.Contains(c.refs, Ref{Kind: gr.Kind, ID: gr.ID})
}

// LiveGrants returns the actor's grants whose resources are live: the ones
// access counts (AD-4: grants on missing or trashed resources are ignored).
func (a Actor) LiveGrants() []Grant {
	if a.grants == nil {
		return nil
	}
	var out []Grant
	for _, gr := range a.grants.grants {
		if a.grants.live(gr) {
			out = append(out, gr)
		}
	}
	return out
}

// CanGrant reports whether the actor may grant (or revoke) role on the
// target: they administer it, and never above their own role (FR-10).
// Editors and read-only users grant nothing.
func CanGrant(actor Actor, t Target, role Role) bool {
	own := RoleOn(actor, t)
	return own >= RoleAdmin && role >= RoleReadOnly && role <= own
}

// ManagesAccounts reports whether the actor may create users and list
// accounts: root, or an admin of any resource (FR-8).
func ManagesAccounts(actor Actor) bool {
	return RoleOn(actor, Target{Kind: KindAccounts}) >= RoleAdmin
}

// Can reports whether the actor may perform the action on the target.
func Can(actor Actor, action Action, target Target) bool {
	if action.MinRole == RolePublic {
		return true
	}
	if actor.IsAnonymous() {
		return false
	}
	if action.MinRole == RoleRoot {
		return actor.Root
	}
	return RoleOn(actor, target) >= action.MinRole
}

// AdminOrOwner is the admin_or_owner rule (AD-4): an Admin on the target
// may act, and so may an Editor whose user id is the target's owner field. A
// command under it registers at Editor, and its handler asks this.
func AdminOrOwner(actor Actor, target Target, ownerID string) bool {
	role := RoleOn(actor, target)
	return role >= RoleAdmin || (role >= RoleEditor && ownerID != "" && ownerID == actor.UserID)
}

// CanRead reports whether the actor can read the target. A denied action on a
// readable target is `forbidden`; on an unreadable one it is `not_found`.
func CanRead(actor Actor, target Target) bool {
	if actor.IsAnonymous() {
		return false
	}
	return RoleOn(actor, target) >= RoleReadOnly
}
