package settings

import (
	"context"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// SingleKeyShortcuts is the personal switch for single-key shortcuts (FR-55,
// WCAG 2.1.4): on unless the user turned it off.
const SingleKeyShortcuts = "single_key_shortcuts"
const CmdSetSingleKeyShortcuts = "settings.SetSingleKeyShortcuts"

// DefaultedStore reads a personal flag that has a default when the user never
// set it. The store behind Reader provides it; it is kept apart from Store so
// each preference adds only what it reads.
type DefaultedStore interface {
	UserBoolOr(ctx context.Context, user, key string, def bool) (bool, error)
}

// SingleKeyShortcuts is the signed-in user's switch, on by default. Like
// every personal setting it needs a user session: tokens are refused.
func (r *Reader) SingleKeyShortcuts(ctx context.Context, actor access.Actor) (bool, error) {
	if actor.IsAnonymous() || actor.Kind != access.KindUser {
		return false, pipeline.Errorf(pipeline.CodeForbidden, "personal settings require a user session")
	}
	s, ok := r.store.(DefaultedStore)
	if !ok {
		return false, errors.New("settings: the store can't read defaulted preferences")
	}
	return s.UserBoolOr(ctx, actor.UserID, SingleKeyShortcuts, true)
}

type SetSingleKeyShortcuts struct {
	Enabled *bool `json:"enabled"`
}

func (*SetSingleKeyShortcuts) File() pipeline.FileRef { return pipeline.InstanceFile() }
func (*SetSingleKeyShortcuts) Target() access.Target  { return access.Target{Kind: "instance"} }
func (*SetSingleKeyShortcuts) Action() string         { return CmdSetSingleKeyShortcuts }
func (*SetSingleKeyShortcuts) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) {
	return nil, nil
}
func (*SetSingleKeyShortcuts) MutatesItem() bool               { return false }
func (*SetSingleKeyShortcuts) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (*SetSingleKeyShortcuts) Inverse() *pipeline.Inverse      { return nil }
func (*SetSingleKeyShortcuts) Audit() string                   { return "" }

// UserOnly: a signed-in session only; tokens and MCP are refused.
func (*SetSingleKeyShortcuts) UserOnly() {}

func init() {
	pipeline.Register(CmdSetSingleKeyShortcuts, access.RoleNone, setSingleKeyShortcuts)
}

func setSingleKeyShortcuts(ctx context.Context, tx pipeline.Tx, actor access.Actor, c *SetSingleKeyShortcuts) (any, error) {
	if c.Enabled == nil {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "enabled must be a boolean")
	}
	if err := tx.Port(Port).(Writer).SetUserBool(ctx, actor.UserID, SingleKeyShortcuts, *c.Enabled); err != nil {
		return nil, err
	}
	return map[string]bool{"enabled": *c.Enabled}, nil
}
