package org

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
	"uuid"
)

// RootTrail writes the daily record of root entering an organization
// (FR-12, AD-5). Adapters call Enter for every root request that names an
// organization, before they answer it; an error means the request must
// fail. It remembers what it wrote today, so a repeat costs nothing; the
// store keeps the record unique across adapters and restarts.
type RootTrail struct {
	d Dispatcher

	mu   sync.Mutex
	day  string
	seen map[string]bool
}

// NewRootTrail returns a trail that dispatches through d.
func NewRootTrail(d Dispatcher) *RootTrail { return &RootTrail{d: d} }

// EnterSession records root's session entering orgID.
func (t *RootTrail) EnterSession(ctx context.Context, s SessionInfo, orgID string) error {
	if !s.Root || s.RootLimited {
		return nil
	}
	return t.enter(ctx, "session", credentialName(s.Hash), orgID)
}

// EnterToken records root's access token entering orgID.
func (t *RootTrail) EnterToken(ctx context.Context, tok TokenInfo, orgID string) error {
	if !tok.Root || tok.RootLimited {
		return nil
	}
	return t.enter(ctx, "token", tok.ID, orgID)
}

func (t *RootTrail) enter(ctx context.Context, via, cred, orgID string) error {
	if t == nil || !shared.IsUUIDv7(orgID) || cred == "" {
		return nil
	}
	day := now().Format("2006-01-02")
	key := via + ":" + cred + ":" + orgID
	t.mu.Lock()
	if t.day != day {
		t.day, t.seen = day, map[string]bool{}
	}
	done := t.seen[key]
	t.mu.Unlock()
	if done {
		return nil
	}
	payload, err := json.Marshal(RecordRootAccess{OrgID: orgID, Credential: cred, Via: via})
	if err != nil {
		return err
	}
	b, err := t.d.Dispatch(ctx, pipeline.Envelope{
		CommandID: uuid.NewV7().String(),
		Name:      CmdRecordRootAccess,
		Payload:   payload,
		Actor:     access.RootActor(RootUserID),
	})
	if err != nil {
		return err
	}
	// An organization that does not exist (yet) is not remembered: a create
	// names its new organization before there is one.
	var res rootAccessResult
	if json.Unmarshal(b, &res) != nil || !res.Live {
		return nil
	}
	t.mu.Lock()
	if t.day == day {
		t.seen[key] = true
	}
	t.mu.Unlock()
	return nil
}
