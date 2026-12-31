package pipeline

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// ChoicesDone says that someone finished choosing in the choice lists of a
// page or an issue. There is one per item, for all its choice lists. It is
// here because the kb and issues modules, which store it, may not import each
// other.
type ChoicesDone struct {
	// By names who marked it: the agent's identifier, else the user, with the
	// client for an agent.
	By string `json:"by"`
	// UserID and User are the user who marked it, or whose agent did.
	UserID string `json:"userId"`
	User   string `json:"user"`
	// Kind is user or agent, as access.ActorKind spells them.
	Kind string `json:"kind"`
	// Client is the agent's client name, "" for a person.
	Client string `json:"client"`
	// Agent is the identifier the agent gave itself, "" for none.
	Agent string    `json:"agent"`
	At    time.Time `json:"at"`
	// Current is false once an option, a tick or a list's kind differs from
	// what was marked.
	Current bool `json:"current"`
	// Digest is doc.ChoicesDigest of what was marked.
	Digest string `json:"-"`
}

// NewChoicesDone is the mark of the actor, on choices with the digest.
func NewChoicesDone(a access.Actor, at time.Time, digest string) ChoicesDone {
	m := ChoicesDone{UserID: a.UserID, User: a.Name, Kind: string(a.Kind), Client: a.Client, Agent: a.Agent,
		At: at, Current: true, Digest: digest}
	return m.Named()
}

// Named is the mark with By filled in from what is stored.
func (m ChoicesDone) Named() ChoicesDone {
	m.By = m.Agent
	if m.By == "" {
		m.By = access.Actor{Kind: access.ActorKind(m.Kind), Name: m.User, Client: m.Client}.Label()
	}
	return m
}

// ChoicesPort stores the marks of one kind of item. The storage ports of the
// kb and issues modules both have it.
type ChoicesPort interface {
	// ChoicesDone reads the item's mark, nil for none, with Current not known.
	ChoicesDone(ctx context.Context, itemID string) (*ChoicesDone, error)
	// SetChoicesDone stores the mark in place of any other.
	SetChoicesDone(ctx context.Context, itemID string, m ChoicesDone) error
	ClearChoicesDone(ctx context.Context, itemID string) error
}
