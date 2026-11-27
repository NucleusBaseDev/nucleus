// Package access resolves permissions (AD-4, AD-5). It is the only place that
// decides whether an actor may perform an action on a target.
//
// v0 is root-only: the root bypass is real, grants arrive with a later
// accounts story. Until then every non-root actor has no role anywhere.
package access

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
	// Root is true for the instance root user while root access is on (AD-5).
	Root bool
	// Name is the user's display name (the username in v0), for labels.
	Name string
	// Client is the agent's client name (MCP clientInfo, else the token
	// name); empty for users.
	Client string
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

// Target is the resource an action is authorized against.
type Target struct {
	// Kind is the resource kind: "instance", "org", "workspace", "project",
	// "kb", "folder", "page", "issue", "comment".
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
func RoleOn(actor Actor, _ Target) Role {
	if actor.IsAnonymous() {
		return RoleNone
	}
	if actor.Root {
		return RoleAdmin
	}
	return RoleNone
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

// CanRead reports whether the actor can read the target. A denied action on a
// readable target is `forbidden`; on an unreadable one it is `not_found`.
func CanRead(actor Actor, target Target) bool {
	if actor.IsAnonymous() {
		return false
	}
	return RoleOn(actor, target) >= RoleReadOnly
}
