// Package settings owns personal preference resolution and writes.
package settings

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const PointerFocus = "pointer_focus"
const CmdSetPointerFocus = "settings.SetPointerFocus"
const Port = "settings.user"

type Store interface {
	UserBool(context.Context, string, string) (bool, error)
}
type Writer interface {
	SetUserBool(context.Context, string, string, bool) error
}
type Reader struct{ store Store }

func NewReader(s Store) *Reader { return &Reader{store: s} }
func (r *Reader) User(ctx context.Context, actor access.Actor) (bool, error) {
	if actor.IsAnonymous() || actor.Kind != access.KindUser {
		return false, pipeline.Errorf(pipeline.CodeForbidden, "personal settings require a user session")
	}
	return r.store.UserBool(ctx, actor.UserID, PointerFocus)
}

type SetPointerFocus struct {
	Enabled *bool `json:"enabled"`
}

func (*SetPointerFocus) File() pipeline.FileRef                          { return pipeline.InstanceFile() }
func (*SetPointerFocus) Target() access.Target                           { return access.Target{Kind: "instance"} }
func (*SetPointerFocus) Action() string                                  { return CmdSetPointerFocus }
func (*SetPointerFocus) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (*SetPointerFocus) MutatesItem() bool                               { return false }
func (*SetPointerFocus) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (*SetPointerFocus) Inverse() *pipeline.Inverse                      { return nil }
func (*SetPointerFocus) Audit() string                                   { return "" }
func (*SetPointerFocus) UserOnly()                                       {}
func init()                                                              { pipeline.Register(CmdSetPointerFocus, access.RoleNone, setPointerFocus) }
func setPointerFocus(ctx context.Context, tx pipeline.Tx, actor access.Actor, c *SetPointerFocus) (any, error) {
	if c.Enabled == nil {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "enabled must be a boolean")
	}
	if err := tx.Port(Port).(Writer).SetUserBool(ctx, actor.UserID, PointerFocus, *c.Enabled); err != nil {
		return nil, err
	}
	return map[string]bool{"enabled": *c.Enabled}, nil
}
