package org

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Reader is the org module's query interface for adapters. Every list and
// read is filtered by access (AD-4).
type Reader struct {
	store Store
	// rootReady caches "root has a password": once true it never turns false.
	rootReady atomic.Bool
}

// NewReader returns a Reader over s.
func NewReader(s Store) *Reader { return &Reader{store: s} }

// SetupRequired reports whether root still has no password (AD-33 gate).
func (r *Reader) SetupRequired(ctx context.Context) (bool, error) {
	if r.rootReady.Load() {
		return false, nil
	}
	root, err := r.store.RootUser(ctx)
	if err != nil {
		return false, err
	}
	if root.PasswordHash == "" {
		return true, nil
	}
	r.rootReady.Store(true)
	return false, nil
}

// Session returns the session with this hash when it is valid at now.
// Expired, idle or deactivated sessions are treated as no session.
func (r *Reader) Session(ctx context.Context, hash string, now time.Time) (SessionInfo, bool, error) {
	if !validSessionHash(hash) {
		return SessionInfo{}, false, nil
	}
	s, ok, err := r.store.Session(ctx, hash)
	if err != nil || !ok || !s.Valid(now) {
		return SessionInfo{}, false, err
	}
	return s, true, nil
}

// Actor builds the request's actor from a valid session (AD-4: per request).
func (s SessionInfo) Actor() access.Actor {
	a := access.UserActor(s.UserID)
	if s.Root {
		a = access.RootActor(s.UserID)
		a.RootLimited = s.RootLimited
	}
	if !s.Root || s.RootLimited {
		a = a.WithGrants(s.Grants, s.Ancestry)
	}
	a.Name = s.Username
	a.CreatesOrgs = s.Root || s.CreatesOrgs
	return a
}

// OrgSummary is an organization as listed to an actor.
type OrgSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// OrgDetail is one organization with its workspaces.
type OrgDetail struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Mode       string      `json:"mode,omitempty"`
	Workspaces []Workspace `json:"workspaces"`
	// RootAccess tells every member whether root can open this organization's
	// content, since member lists never show root (FR-12).
	RootAccess bool `json:"rootAccess"`
}

func orgTarget(id string) access.Target { return access.Target{Kind: "org", ID: id, OrgID: id} }

// Orgs lists the organizations the actor can see, oldest first.
func (r *Reader) Orgs(ctx context.Context, a access.Actor) ([]OrgSummary, error) {
	regs, err := r.store.Orgs(ctx)
	if err != nil {
		return nil, err
	}
	out := []OrgSummary{}
	for _, o := range regs {
		if access.Visible(a, orgTarget(o.ID)) {
			out = append(out, OrgSummary{ID: o.ID, Name: o.Name})
		}
	}
	return out, nil
}

// TrashedOrgs lists the instance trash: root only (owner decision,
// BEN-39); to anyone else it does not exist (`not_found`, AD-4).
func (r *Reader) TrashedOrgs(ctx context.Context, a access.Actor) ([]TrashedOrg, error) {
	if !a.Root || a.Kind != access.KindUser {
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "not found")
	}
	out, err := r.store.TrashedOrgs(ctx)
	if out == nil {
		out = []TrashedOrg{}
	}
	return out, err
}

// Org returns one organization the actor can read; false when it does not
// exist or the actor cannot read it (both are `not_found`, AD-4).
func (r *Reader) Org(ctx context.Context, a access.Actor, id string) (OrgDetail, bool, error) {
	if !shared.IsUUIDv7(id) || !access.Visible(a, orgTarget(id)) {
		return OrgDetail{}, false, nil
	}
	regs, err := r.store.Orgs(ctx)
	if err != nil {
		return OrgDetail{}, false, err
	}
	var name string
	for _, o := range regs {
		if o.ID == id {
			name = o.Name
			break
		}
	}
	if name == "" {
		return OrgDetail{}, false, nil
	}
	o, ws, ok, err := r.store.OrgFile(ctx, id)
	if err != nil || !ok {
		return OrgDetail{}, false, err
	}
	// Only the workspaces the actor can see (AD-4 visibility).
	visible := []Workspace{}
	for _, w := range ws {
		if access.Visible(a, access.Target{Kind: ResourceWorkspace, ID: w.ID, OrgID: id}) {
			visible = append(visible, w)
		}
	}
	rootAccess, err := r.store.RootAccess(ctx)
	if err != nil {
		return OrgDetail{}, false, err
	}
	return OrgDetail{ID: o.ID, Name: name, Mode: o.Mode, Workspaces: visible, RootAccess: rootAccess}, true, nil
}
