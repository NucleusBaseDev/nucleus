package settings

import (
	"context"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const (
	CmdSetAppearance = "settings.SetAppearance"
	lightFlag        = "appearance_light"
	darkFlag         = "appearance_dark"
	safeFlag         = "safe_mode"
)

type Appearance struct {
	Appearance string `json:"appearance"`
	SafeMode   bool   `json:"safeMode"`
}

// Read the related flags in one snapshot, including after a partial write.
type appearanceStore interface {
	UserFlags(context.Context, string, [3]string) (map[string]bool, error)
}

func readAppearance(ctx context.Context, store appearanceStore, user string) (Appearance, error) {
	flags, err := store.UserFlags(ctx, user, [3]string{lightFlag, darkFlag, safeFlag})
	if err != nil {
		return Appearance{}, err
	}
	choice := "system"
	if flags[lightFlag] {
		choice = "light"
	} else if flags[darkFlag] {
		choice = "dark"
	}
	return Appearance{choice, flags[safeFlag]}, nil
}

func (r *Reader) Appearance(ctx context.Context, actor access.Actor) (Appearance, error) {
	if actor.IsAnonymous() || actor.Kind != access.KindUser {
		return Appearance{}, pipeline.Errorf(pipeline.CodeForbidden, "personal settings require a user session")
	}
	store, ok := r.store.(appearanceStore)
	if !ok {
		return Appearance{}, errors.New("settings: the store can't read appearance")
	}
	return readAppearance(ctx, store, actor.UserID)
}

type SetAppearance struct {
	Appearance *string `json:"appearance,omitempty"`
	SafeMode   *bool   `json:"safeMode,omitempty"`
}

func (*SetAppearance) File() pipeline.FileRef { return pipeline.InstanceFile() }
func (*SetAppearance) Target() access.Target  { return access.Target{Kind: "instance"} }
func (*SetAppearance) Action() string         { return CmdSetAppearance }
func (*SetAppearance) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) {
	return nil, nil
}
func (*SetAppearance) MutatesItem() bool               { return false }
func (*SetAppearance) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (*SetAppearance) Inverse() *pipeline.Inverse      { return nil }
func (*SetAppearance) Audit() string                   { return "" }

// UserOnly: a signed-in session only; tokens and MCP are refused.
func (*SetAppearance) UserOnly() {}

func init() {
	pipeline.Register(CmdSetAppearance, access.RoleNone, setAppearance)
}

func setAppearance(ctx context.Context, tx pipeline.Tx, actor access.Actor, c *SetAppearance) (any, error) {
	if c.Appearance == nil && c.SafeMode == nil {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "provide appearance or safeMode")
	}
	w := tx.Port(Port).(interface {
		Writer
		appearanceStore
	})
	if c.Appearance != nil {
		choice := *c.Appearance
		if choice != "light" && choice != "dark" && choice != "system" {
			return nil, pipeline.Errorf(pipeline.CodeValidation, "appearance must be light, dark or system")
		}
		if err := w.SetUserBool(ctx, actor.UserID, lightFlag, choice == "light"); err != nil {
			return nil, err
		}
		if err := w.SetUserBool(ctx, actor.UserID, darkFlag, choice == "dark"); err != nil {
			return nil, err
		}
	}
	if c.SafeMode != nil {
		if err := w.SetUserBool(ctx, actor.UserID, safeFlag, *c.SafeMode); err != nil {
			return nil, err
		}
	}
	return readAppearance(ctx, w, actor.UserID)
}
