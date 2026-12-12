// Package settings owns personal preference resolution and writes.
package settings

import (
	"context"
	"time"
	_ "time/tzdata" // IANA zones are available on minimal installations too.

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const PointerFocus = "pointer_focus"
const CmdSetPointerFocus = "settings.SetPointerFocus"
const Port = "settings.user"
const CmdSeedTimeZone = "settings.SeedTimeZone"

type Store interface {
	UserBool(context.Context, string, string) (bool, error)
	UserTimeZone(context.Context, string) (string, error)
}
type Writer interface {
	SetUserBool(context.Context, string, string, bool) error
	SeedUserTimeZone(context.Context, string, string) (string, error)
}

// TimeZone resolves a user's preference for both sessions and token owners.
// An empty preference uses UTC and reports that it is a fallback.
func (r *Reader) TimeZone(ctx context.Context, actor access.Actor) (string, bool, error) {
	if actor.IsAnonymous() || actor.UserID == "" {
		return "", false, pipeline.Errorf(pipeline.CodeForbidden, "personal settings require an identity")
	}
	zone, err := r.store.UserTimeZone(ctx, actor.UserID)
	if err != nil {
		return "", false, err
	}
	if zone == "" {
		return "UTC", true, nil
	}
	return zone, false, nil
}

type SeedTimeZone struct {
	TimeZone string `json:"timeZone"`
}

func (*SeedTimeZone) File() pipeline.FileRef                          { return pipeline.InstanceFile() }
func (*SeedTimeZone) Target() access.Target                           { return access.Target{Kind: "instance"} }
func (*SeedTimeZone) Action() string                                  { return CmdSeedTimeZone }
func (*SeedTimeZone) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (*SeedTimeZone) MutatesItem() bool                               { return false }
func (*SeedTimeZone) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (*SeedTimeZone) Inverse() *pipeline.Inverse                      { return nil }
func (*SeedTimeZone) Audit() string                                   { return "" }
func (*SeedTimeZone) UserOnly()                                       {}
func init()                                                           { pipeline.Register(CmdSeedTimeZone, access.RoleNone, seedTimeZone) }
func seedTimeZone(ctx context.Context, tx pipeline.Tx, actor access.Actor, c *SeedTimeZone) (any, error) {
	if c.TimeZone == "" || c.TimeZone == "Local" {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "invalid time zone")
	}
	if _, err := time.LoadLocation(c.TimeZone); err != nil {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "invalid time zone")
	}
	zone, err := tx.Port(Port).(Writer).SeedUserTimeZone(ctx, actor.UserID, c.TimeZone)
	if err != nil {
		return nil, err
	}
	return map[string]string{"timeZone": zone}, nil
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
