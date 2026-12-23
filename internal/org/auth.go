package org

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Password work (argon2id) runs before Dispatch, never inside the instance
// write transaction, so one sign-in never holds up every other instance
// write. The result travels to the handler in the context, under a key only
// this package can set: a client cannot forge it through a payload.

type authCtxKey int

const (
	signInKey authCtxKey = iota + 1
	newPasswordKey
	currentPasswordKey
)

type signInCheck struct {
	fold   string
	userID string
	hash   string // the stored hash the password was verified against
	match  bool
}

// CheckSignIn verifies username and password against the stored hash and
// returns ctx carrying the outcome for org.SignIn. It always costs one
// argon2id derivation: unknown users and users without a password are
// checked against a dummy hash.
func (r *Reader) CheckSignIn(ctx context.Context, username, password string) (context.Context, error) {
	fold := foldName(username)
	u, found, err := r.store.UserByUsername(ctx, fold)
	if err != nil {
		return ctx, err
	}
	hash := u.PasswordHash
	if !found || hash == "" {
		hash = dummyHash()
	}
	match := VerifyPassword(password, hash) && found && u.PasswordHash != ""
	return context.WithValue(ctx, signInKey, signInCheck{fold: fold, userID: u.ID, hash: u.PasswordHash, match: match}), nil
}

// PrepareNewPassword checks the password rules and hashes the password,
// returning ctx carrying the hash for org.SetupRoot and org.InitRootPassword.
func PrepareNewPassword(ctx context.Context, password string) (context.Context, error) {
	if r := passwordProblem(password); r != "" {
		return ctx, shared.Invalid(r, "password must be %d to %d characters", MinPasswordLen, maxPasswordLen)
	}
	hash, err := HashPassword(password)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, newPasswordKey, hash), nil
}

func preparedHash(ctx context.Context) (string, error) {
	h, ok := ctx.Value(newPasswordKey).(string)
	if !ok || h == "" {
		return "", pipeline.Errorf(pipeline.CodeUnavailable, "password was not prepared")
	}
	return h, nil
}

// WarmUp computes the dummy hash now, so the first unknown-user sign-in
// costs one derivation like every other.
func WarmUp() { dummyHash() }

// Internal reports whether a command is dispatched by the server only and
// must never be accepted from an adapter.
func Internal(name string) bool {
	return name == CmdInitRootPassword || name == CmdRecordSignInLimited || name == CmdRecordLocalUnlock ||
		name == CmdRecordRootAccess
}

// SessionExpiredBefore returns the cut-offs at now: sessions created before
// created, or last seen before seen, are expired (AD-33).
func SessionExpiredBefore(now time.Time) (created, seen time.Time) {
	return now.Add(-SessionLifetime), now.Add(-SessionIdle)
}
