// Package access resolves permissions (AD-4, AD-5). It is the only place that
// decides whether an actor may perform an action on a target.
//
// This is the scaffold seam: the root bypass is real, grants arrive with the
// accounts story. Until then every non-root actor has no role anywhere.
package access

// Role is the role an actor holds on a resource, or the minimum role an
// action requires. Roles are ordered: None < ReadOnly < Editor < Admin < Root.
type Role int

const (
	RoleNone Role = iota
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
}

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
	if actor.Root {
		return RoleAdmin
	}
	return RoleNone
}

// Can reports whether the actor may perform the action on the target.
func Can(actor Actor, action Action, target Target) bool {
	if action.MinRole == RoleRoot {
		return actor.Root
	}
	return RoleOn(actor, target) >= action.MinRole
}

// CanRead reports whether the actor can read the target. A denied action on a
// readable target is `forbidden`; on an unreadable one it is `not_found`.
func CanRead(actor Actor, target Target) bool {
	return RoleOn(actor, target) >= RoleReadOnly
}
