package org

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The one-time setup token (FR-3, AD-33) lives in memory only, as its
// SHA-256, until root's password is set.
var (
	setupMu   sync.Mutex
	setupHash []byte
)

// NewSetupToken makes a 256-bit setup token, keeps it in memory and returns
// it for `serve` to print once.
func NewSetupToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	setupMu.Lock()
	sum := sha256.Sum256([]byte(tok))
	setupHash = sum[:]
	setupMu.Unlock()
	return tok, nil
}

// DiscardSetupToken forgets the setup token. Called once root setup has
// committed, so the token is accepted exactly once.
func DiscardSetupToken() {
	setupMu.Lock()
	setupHash = nil
	setupMu.Unlock()
}

// setupTokenMatches compares tok with the setup token in constant time.
func setupTokenMatches(tok string) bool {
	sum := sha256.Sum256([]byte(tok))
	setupMu.Lock()
	want := setupHash
	setupMu.Unlock()
	if want == nil {
		return false
	}
	return subtle.ConstantTimeCompare(sum[:], want) == 1
}

// Dispatcher is what PrepareRoot needs from the pipeline.
type Dispatcher interface {
	Dispatch(ctx context.Context, env pipeline.Envelope) (json.RawMessage, error)
}

// PrepareRoot runs on `serve`, before the server listens:
//   - root has a password: envPassword is ignored, with a warning if it
//     differs; no setup token is made.
//   - envPassword is set: it must be at least 12 characters and becomes
//     root's password.
//   - otherwise a setup token is made and returned for printing.
func PrepareRoot(ctx context.Context, d Dispatcher, s Store, envPassword string, log *slog.Logger) (token string, err error) {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	root, err := s.RootUser(ctx)
	if err != nil {
		return "", err
	}
	WarmUp()
	if root.PasswordHash != "" {
		DiscardSetupToken()
		if envPassword != "" && !VerifyPassword(envPassword, root.PasswordHash) {
			log.Warn("NUCLEUS_ROOT_PASSWORD is ignored: root already has a different password")
		}
		return "", nil
	}
	if envPassword != "" {
		if !ValidPassword(envPassword) {
			return "", fmt.Errorf("NUCLEUS_ROOT_PASSWORD must be %d to %d characters", MinPasswordLen, maxPasswordLen)
		}
		pctx, err := PrepareNewPassword(ctx, envPassword)
		if err != nil {
			return "", err
		}
		if _, err := d.Dispatch(pctx, pipeline.Envelope{
			CommandID: uuid.NewV7().String(),
			Name:      CmdInitRootPassword,
			Payload:   json.RawMessage(`{}`),
			Actor:     access.RootActor(RootUserID),
		}); err != nil {
			return "", fmt.Errorf("set root password: %w", err)
		}
		DiscardSetupToken()
		log.Info("root password set from NUCLEUS_ROOT_PASSWORD")
		return "", nil
	}
	return NewSetupToken()
}
