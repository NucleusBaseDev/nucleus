package kb

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// PurposePort stores what a folder holds (FR-35, AD-23).
type PurposePort interface {
	SetFolderPurpose(ctx context.Context, id, purpose string) error
}

// ---- kb.SetFolderPurpose ----------------------------------------------------

// SetFolderPurpose sets or, with "", clears what a folder holds. A field
// command: last write wins (AD-12). Users and agents may run it.
type SetFolderPurpose struct {
	orgCmd
	FolderID string `json:"folderId"`
	Purpose  string `json:"purpose"`
}

func (c *SetFolderPurpose) Action() string        { return CmdSetFolderPurpose }
func (c *SetFolderPurpose) Target() access.Target { return c.target(KindFolder, c.FolderID) }

// cleanPurpose trims a purpose and checks it: one line of at most
// MaxPurposeLen characters; "" (or nothing visible) clears it.
func cleanPurpose(s string) (string, error) {
	t := strings.TrimFunc(norm.NFC.String(s), shared.Invisible)
	switch {
	case utf8.RuneCountInString(t) > MaxPurposeLen:
		return "", shared.Invalid("purpose_long", "purpose is over %d characters", MaxPurposeLen)
	case strings.ContainsFunc(t, unicode.IsControl):
		return "", shared.Invalid("purpose_control", "purpose is one line, without control characters")
	}
	return t, nil
}

func setFolderPurpose(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetFolderPurpose) (any, error) {
	if err := shared.CheckID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	purpose, err := cleanPurpose(c.Purpose)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	f, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if f.Purpose == purpose {
		return itemResult{KindFolder, f.ID}, nil
	}
	if err := p.SetFolderPurpose(ctx, f.ID, purpose); err != nil {
		return nil, err
	}
	c.changed(KindFolder, f.ID)
	return itemResult{KindFolder, f.ID}, nil
}
