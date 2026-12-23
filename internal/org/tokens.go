package org

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Access tokens (CAP-14, AD-33, NFR-8): the credential an agent presents on
// /mcp. A token is "nuc_" followed by 256 random bits in unpadded base32.
// Only the SHA-256 of the whole token is ever stored or put in a command
// payload; the secret itself is shown once, in the create response.

const (
	// TokenPrefix starts every access token.
	TokenPrefix = "nuc_"
	// MaxTokenNameLen caps a token's name, and an agent's client name.
	MaxTokenNameLen = 80

	tokenSecretBytes = 32
	// tokenHintLen is how many characters after the prefix the list shows.
	tokenHintLen = 8
)

// Page sizes of the token list (Conventions: Pagination).
const (
	DefaultTokenPageSize = 100
	MaxTokenPageSize     = 500
)

var tokenEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// tokenLen is the length of every well-formed token.
var tokenLen = len(TokenPrefix) + tokenEncoding.EncodedLen(tokenSecretBytes)

// AccessToken is a row of instance.db access_token.
type AccessToken struct {
	ID     string
	UserID string
	Name   string
	// NameFold is the form active names are unique by, per user.
	NameFold string
	// Hash is the hex SHA-256 of the whole token.
	Hash string
	// PrefixHint is the first 8 characters after "nuc_".
	PrefixHint string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
}

// TokenInfo is an access token joined with its user.
type TokenInfo struct {
	AccessToken
	Username string
	Root     bool
	// RootLimited: root while the root_access setting is off (BEN-30).
	RootLimited bool
	Deactivated bool
	CreatesOrgs bool
	// Grants are the user's grants, read with the token (AD-4): an agent
	// never does more than its user.
	Grants   []Grant
	Ancestry Ancestry
}

// Valid reports whether the token may be used: not revoked and its user
// active.
func (t TokenInfo) Valid() bool { return t.RevokedAt == nil && !t.Deactivated }

// Actor builds the request's agent actor (AD-14, AD-18): the token's user,
// labelled with the client's self-reported name, or the token's name when it
// gives none. Like a session's actor it carries Root (AD-4: per request).
func (t TokenInfo) Actor(client string) access.Actor {
	c := cleanClientName(client)
	if c == "" {
		c = cleanClientName(t.Name)
	}
	a := access.AgentActor(t.UserID, t.Username, c)
	a.Root, a.RootLimited = t.Root, t.Root && t.RootLimited
	a.CreatesOrgs = t.Root || t.CreatesOrgs
	if !t.Root || t.RootLimited {
		a = a.WithGrants(t.Grants, t.Ancestry)
	}
	return a
}

// cleanClientName makes a self-reported name safe in a label: control and
// format characters (and line separators) are removed, the rest trimmed and
// capped at MaxTokenNameLen characters.
func cleanClientName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > MaxTokenNameLen {
		s = strings.TrimSpace(string(r[:MaxTokenNameLen]))
	}
	return s
}

// NewTokenSecret makes a fresh token: raw is the secret shown once; hash and
// prefixHint are the only parts of it that go into org.CreateAccessToken.
func NewTokenSecret() (raw, hash, prefixHint string, err error) {
	b := make([]byte, tokenSecretBytes)
	if _, err := rand.Read(b); err != nil {
		return "", "", "", err
	}
	raw = TokenPrefix + tokenEncoding.EncodeToString(b)
	return raw, hashToken(raw), raw[len(TokenPrefix):][:tokenHintLen], nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// base32Alphabet reports whether s holds only unpadded base32 characters.
func base32Alphabet(s string) bool {
	for _, c := range s {
		if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}

func wellFormedToken(raw string) bool {
	rest, ok := strings.CutPrefix(raw, TokenPrefix)
	return ok && len(raw) == tokenLen && base32Alphabet(rest)
}

// Token resolves a presented token to its user. Unknown, malformed and
// revoked tokens, and tokens of deactivated users, are all just false. It
// reads instance.db on every call: nothing is cached across requests.
func (r *Reader) Token(ctx context.Context, raw string) (TokenInfo, bool, error) {
	if !wellFormedToken(raw) {
		return TokenInfo{}, false, nil
	}
	t, ok, err := r.store.Token(ctx, hashToken(raw))
	if err != nil || !ok || !t.Valid() {
		return TokenInfo{}, false, err
	}
	return t, true, nil
}

// TokenSummary is a token as its owner sees it listed: never the secret or
// its hash.
type TokenSummary struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	PrefixHint string     `json:"prefixHint"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
}

// TokenList is one page of a user's tokens, newest first. ActiveCount counts
// every unrevoked token, not just this page's.
type TokenList struct {
	Tokens      []TokenSummary `json:"tokens"`
	ActiveCount int            `json:"activeCount"`
	NextCursor  string         `json:"nextCursor,omitempty"`
}

// Tokens lists the actor's own tokens. Only a signed-in user may: an agent is
// `forbidden`. cursor is a previous page's NextCursor.
func (r *Reader) Tokens(ctx context.Context, a access.Actor, cursor string, limit int) (TokenList, error) {
	if a.IsAnonymous() {
		return TokenList{}, pipeline.Errorf(pipeline.CodeUnauthenticated, "listing tokens needs a signed-in user")
	}
	if a.Kind != access.KindUser {
		return TokenList{}, pipeline.Errorf(pipeline.CodeForbidden, "tokens are only for signed-in users")
	}
	if cursor != "" && !shared.IsUUIDv7(cursor) {
		return TokenList{}, shared.Invalid("cursor", "cursor is not one this list returned")
	}
	if limit <= 0 {
		limit = DefaultTokenPageSize
	}
	limit = min(limit, MaxTokenPageSize)
	ts, active, err := r.store.Tokens(ctx, a.UserID, cursor, limit+1)
	if err != nil {
		return TokenList{}, err
	}
	out := TokenList{Tokens: []TokenSummary{}, ActiveCount: active}
	if len(ts) > limit {
		ts = ts[:limit]
		out.NextCursor = ts[limit-1].ID
	}
	for _, t := range ts {
		out.Tokens = append(out.Tokens, TokenSummary{
			ID: t.ID, Name: t.Name, PrefixHint: t.PrefixHint,
			CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt, RevokedAt: t.RevokedAt,
		})
	}
	return out, nil
}

// cleanTokenName trims a token name and checks it: 1 to MaxTokenNameLen
// characters, not only invisible ones, no control characters. fold is the
// form names are unique by.
func cleanTokenName(s string) (name, fold string, err error) {
	name = strings.TrimFunc(norm.NFC.String(s), shared.Invisible)
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "", "", shared.Invalid("name_empty", "token name is empty")
	case n > MaxTokenNameLen:
		return "", "", shared.Invalid("name_long", "token name is over %d characters", MaxTokenNameLen)
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", "", shared.Invalid("name_control", "token name contains a control character")
	}
	return name, norm.NFC.String(cases.Fold().String(name)), nil
}

// ---- org.CreateAccessToken --------------------------------------------------

// CreateAccessToken stores a new access token for the signed-in user. The
// secret never enters the payload: the adapter makes it with NewTokenSecret
// and sets TokenHash and PrefixHint, never the client. No result is stored
// for replay (pipeline.NoStoredResult). A create whose TokenID is already the
// caller's changes nothing and is not audited again: its result says
// Created=false, and the secret cannot be shown.
type CreateAccessToken struct {
	instanceCmd
	TokenID    string `json:"tokenId"`
	Name       string `json:"name"`
	TokenHash  string `json:"tokenHash"`
	PrefixHint string `json:"prefixHint"`

	userID   string
	stored   string
	replayed bool
}

// tokenTarget names a token for authorization, the audit row and the
// dispatch log line. Anything but an id is left out, so a client that sends a
// secret as the id never gets it logged.
func tokenTarget(id string) access.Target {
	if !shared.IsUUIDv7(id) {
		id = ""
	}
	return access.Target{Kind: "access_token", ID: id}
}

func (c *CreateAccessToken) Target() access.Target { return tokenTarget(c.TokenID) }
func (c *CreateAccessToken) Action() string        { return CmdCreateAccessToken }
func (c *CreateAccessToken) NoStoredResult()       {}
func (c *CreateAccessToken) UserOnly()             {}
func (c *CreateAccessToken) Audit() string {
	if c.replayed {
		return ""
	}
	return AuditTokenCreated
}

// AuditDetails names the token; nothing derived from the secret.
func (c *CreateAccessToken) AuditDetails() map[string]any {
	return map[string]any{"userId": c.userID, "tokenId": c.TokenID, "name": c.stored}
}

// AccessTokenResult is org.CreateAccessToken's result. The adapter, which
// holds the secret, adds it to the response only when Created.
type AccessTokenResult struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created bool   `json:"created"`
}

func createAccessToken(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateAccessToken) (any, error) {
	if !shared.IsUUIDv7(c.TokenID) {
		return nil, shared.Invalid("token_id", "tokenId must be a lowercase UUIDv7")
	}
	name, fold, err := cleanTokenName(c.Name)
	if err != nil {
		return nil, err
	}
	// Both are the adapter's: a SHA-256 and the first characters of a token.
	if !validSessionHash(c.TokenHash) || len(c.PrefixHint) != tokenHintLen || !base32Alphabet(c.PrefixHint) {
		return nil, shared.Invalid("token", "missing token")
	}
	p := instancePort(tx)
	old, found, err := p.TokenByID(ctx, c.TokenID)
	if err != nil {
		return nil, err
	}
	if found {
		if old.UserID != a.UserID {
			return nil, pipeline.Errorf(pipeline.CodeConflict, "that tokenId is already used").
				WithDetails(map[string]any{"reason": "token_id_taken"})
		}
		c.replayed = true
		return AccessTokenResult{ID: old.ID, Name: old.Name}, nil
	}
	taken, err := p.TokenNameTaken(ctx, a.UserID, fold)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, pipeline.Errorf(pipeline.CodeConflict, "an active token already has that name").
			WithDetails(map[string]any{"reason": "name_taken"})
	}
	if err := p.InsertToken(ctx, AccessToken{
		ID: c.TokenID, UserID: a.UserID, Name: name, NameFold: fold,
		Hash: c.TokenHash, PrefixHint: c.PrefixHint, CreatedAt: now(),
	}); err != nil {
		return nil, err
	}
	c.userID, c.stored = a.UserID, name
	return AccessTokenResult{ID: c.TokenID, Name: name, Created: true}, nil
}

// ---- org.RevokeAccessToken --------------------------------------------------

// RevokeAccessToken revokes one of the signed-in user's tokens; it is refused
// on its next request. Idempotent: revoking a revoked token succeeds and is
// not audited again. An unknown token and another user's are `not_found`.
type RevokeAccessToken struct {
	instanceCmd
	TokenID string `json:"tokenId"`

	userID   string
	name     string
	repeated bool
}

func (c *RevokeAccessToken) Target() access.Target { return tokenTarget(c.TokenID) }
func (c *RevokeAccessToken) Action() string        { return CmdRevokeAccessToken }
func (c *RevokeAccessToken) UserOnly()             {}
func (c *RevokeAccessToken) Audit() string {
	if c.repeated {
		return ""
	}
	return AuditTokenRevoked
}

// AuditDetails names the token; nothing derived from the secret.
func (c *RevokeAccessToken) AuditDetails() map[string]any {
	return map[string]any{"userId": c.userID, "tokenId": c.TokenID, "name": c.name}
}

func revokeAccessToken(ctx context.Context, tx pipeline.Tx, a access.Actor, c *RevokeAccessToken) (any, error) {
	p := instancePort(tx)
	t, found, err := p.TokenByID(ctx, c.TokenID)
	if err != nil {
		return nil, err
	}
	if !found || t.UserID != a.UserID {
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "access token not found")
	}
	c.userID, c.name = t.UserID, t.Name
	if t.RevokedAt != nil {
		c.repeated = true
	} else if err := p.RevokeToken(ctx, t.ID, now()); err != nil {
		return nil, err
	}
	return map[string]any{"id": t.ID, "revoked": true}, nil
}
