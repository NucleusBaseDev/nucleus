package http

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	nethttp "net/http"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const (
	sessionCookie = "nucleus_session"
	csrfHeader    = "X-CSRF-Token"
)

// newSessionID returns a fresh 256-bit session id (the cookie value) and its
// SHA-256 (the only form ever stored or put in a command payload).
func newSessionID() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashSessionID(b), nil
}

func hashSessionID(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// csrfToken is the session's synchronizer token. It is derived from the
// session id, so it is never stored, and knowing the stored hash does not
// give it.
func csrfToken(raw string) string {
	b, _ := base64.RawURLEncoding.DecodeString(raw)
	sum := sha256.Sum256(append([]byte("nucleus-csrf\x00"), b...))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type requestSession struct {
	info org.SessionInfo
	raw  string
}

// session returns the request's valid session, if any.
func (a *api) session(r *nethttp.Request) (requestSession, bool, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return requestSession{}, false, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(b) != 32 {
		return requestSession{}, false, nil
	}
	now := a.now()
	info, ok, err := a.org.Session(r.Context(), hashSessionID(b), now)
	if err != nil || !ok {
		return requestSession{}, false, err
	}
	if a.seen != nil && now.Sub(info.LastSeenAt) >= time.Minute {
		a.seen.SessionSeen(info.Hash, now)
	}
	return requestSession{info: info, raw: c.Value}, true, nil
}

// writeSession returns the session of a request that writes: it needs the
// session's CSRF token too (AD-33).
func (a *api) writeSession(r *nethttp.Request) (requestSession, error) {
	s, ok, err := a.session(r)
	if err != nil {
		return requestSession{}, err
	}
	if !ok {
		return requestSession{}, pipeline.Errorf(pipeline.CodeUnauthenticated, "no valid session")
	}
	got, want := r.Header.Get(csrfHeader), csrfToken(s.raw)
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return requestSession{}, pipeline.Errorf(pipeline.CodeForbidden, "missing or wrong CSRF token")
	}
	return s, nil
}

func setSessionCookie(w nethttp.ResponseWriter, r *nethttp.Request, raw string) {
	nethttp.SetCookie(w, &nethttp.Cookie{
		Name: sessionCookie, Value: raw, Path: "/",
		MaxAge:   int(org.SessionLifetime / time.Second),
		HttpOnly: true, SameSite: nethttp.SameSiteLaxMode, Secure: requestInfo(r).Secure,
	})
}

func clearSessionCookie(w nethttp.ResponseWriter, r *nethttp.Request) {
	nethttp.SetCookie(w, &nethttp.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: nethttp.SameSiteLaxMode, Secure: requestInfo(r).Secure,
	})
}

type userJSON struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Root     bool   `json:"root"`
	// ManagesUsers: root, or an admin of any resource, who may add users
	// (FR-8).
	ManagesUsers bool `json:"managesUsers"`
	// CreatesOrgs: root, or a holder of the create-organization
	// permission (FR-11).
	CreatesOrgs bool `json:"createsOrgs"`
}

type sessionJSON struct {
	SetupRequired bool      `json:"setupRequired"`
	User          *userJSON `json:"user,omitempty"`
	CSRFToken     string    `json:"csrfToken,omitempty"`
}

func (a *api) getSession(w nethttp.ResponseWriter, r *nethttp.Request) {
	required, err := a.org.SetupRequired(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	out := sessionJSON{SetupRequired: required}
	if s, ok, err := a.session(r); err != nil {
		WriteError(w, err)
		return
	} else if ok {
		out.User = sessionUser(s.info)
		out.CSRFToken = csrfToken(s.raw)
	}
	writeJSON(w, nethttp.StatusOK, out)
}

func (a *api) withSession(h func(nethttp.ResponseWriter, *nethttp.Request, requestSession)) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		s, ok, err := a.session(r)
		if err != nil {
			WriteError(w, err)
			return
		}
		if !ok {
			WriteError(w, pipeline.Errorf(pipeline.CodeUnauthenticated, "no valid session"))
			return
		}
		// Root entering an organization is recorded before it is answered
		// (FR-12).
		if err := a.rootTrail.EnterSession(r.Context(), s.info, r.PathValue("orgId")); err != nil {
			WriteError(w, err)
			return
		}
		h(w, r, s)
	}
}

// sessionUser is the signed-in user as the session read and a sign-in
// response both name it, from the session's own grants.
func sessionUser(info org.SessionInfo) *userJSON {
	return &userJSON{ID: info.UserID, Username: info.Username, Root: info.Root, ManagesUsers: info.ManagesUsers(), CreatesOrgs: info.Root || info.CreatesOrgs}
}
