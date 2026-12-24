package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"net/url"
	"strings"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// maxBody caps a command's body, and a pasted text's.
const maxBody = 4 << 20

type commandBody struct {
	CommandID string          `json:"commandId"`
	Payload   json.RawMessage `json:"payload"`
}

// sameOrigin reports whether the request's Origin, when present, names this
// host.
func sameOrigin(r *nethttp.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, requestInfo(r).Host)
}

// setOwned sets a payload field only the adapter may set. Every spelling the
// client sent is dropped first: JSON field matching ignores case, so a
// "tokenhash" beside "tokenHash" would otherwise win.
func setOwned(fields map[string]json.RawMessage, name, value string) {
	for k := range fields {
		if strings.EqualFold(k, name) {
			delete(fields, k)
		}
	}
	fields[name], _ = json.Marshal(value)
}

func clientIP(r *nethttp.Request) string { return requestInfo(r).ClientIP }

// commandCall is one command request on its way to the pipeline.
type commandCall struct {
	env    pipeline.Envelope
	public bool
	// sess is the caller's session; zero for a public command.
	sess   requestSession
	fields map[string]json.RawMessage
	// password and current are the passwords taken out of the payload.
	password, current string
	// made is what the server made for the command.
	made    commandSecrets
	attempt *passwordAttempt
}

// commandSecrets are a sign-in's fresh session id with its hash, or a new
// access token's secret.
type commandSecrets struct{ session, sessionHash, token string }

// command is POST /api/v1/cmd/{name}. Each step refuses on its own, and their
// order matters: who is asking comes before the body is read, and the password
// check before Dispatch.
func (a *api) command(w nethttp.ResponseWriter, r *nethttp.Request) {
	c, err := a.identifyCommand(r)
	if err != nil {
		WriteError(w, err)
		return
	}
	if err := c.decode(w, r); err != nil {
		WriteError(w, err)
		return
	}
	if err := c.takePasswords(); err != nil {
		WriteError(w, err)
		return
	}
	if err := a.enterCommandOrg(r.Context(), c); err != nil {
		WriteError(w, err)
		return
	}
	if err := c.setOwnedFields(); err != nil {
		WriteError(w, err)
		return
	}
	defer c.attempt.release()
	ctx, res, err := a.dispatchCommand(r, c)
	if err != nil {
		WriteError(w, err)
		return
	}
	out, err := a.commandAnswer(ctx, w, r, c, res)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, out)
}

// identifyCommand finds the command and who is asking. Only the exempt
// (public) commands run without a session, as the anonymous actor; every other
// command needs the session and its CSRF token (AD-33).
func (a *api) identifyCommand(r *nethttp.Request) (*commandCall, error) {
	name := r.PathValue("name")
	reg, ok := pipeline.Lookup(name)
	if !ok || org.Internal(name) {
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "no command %s", name)
	}
	c := &commandCall{
		// The zero Envelope actor is anonymous.
		env:     pipeline.Envelope{Name: name, TabID: r.Header.Get("X-Tab-Id")},
		public:  reg.Public(),
		attempt: &passwordAttempt{limit: a.limit, now: a.now},
	}
	if c.public {
		if !sameOrigin(r) {
			return nil, pipeline.Errorf(pipeline.CodeForbidden, "cross-origin request")
		}
		return c, nil
	}
	s, err := a.writeSession(r)
	if err != nil {
		return nil, err
	}
	c.sess, c.env.Actor = s, s.info.Actor()
	return c, nil
}

// decode reads the body: the command id and the payload's fields.
func (c *commandCall) decode(w nethttp.ResponseWriter, r *nethttp.Request) error {
	var body commandBody
	dec := json.NewDecoder(nethttp.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		var tooBig *nethttp.MaxBytesError
		if errors.As(err, &tooBig) {
			return pipeline.Errorf(pipeline.CodeTooLarge, "body over %d bytes", maxBody)
		}
		return pipeline.Errorf(pipeline.CodeValidation, "body must be {commandId, payload}")
	}
	c.env.CommandID, c.fields = body.CommandID, map[string]json.RawMessage{}
	if p := bytes.TrimSpace(body.Payload); len(p) > 0 && !bytes.Equal(p, []byte("null")) {
		if err := json.Unmarshal(p, &c.fields); err != nil {
			return pipeline.Errorf(pipeline.CodeValidation, "payload must be a JSON object")
		}
	}
	return nil
}

// takePasswords moves the passwords out of the payload, which they never
// enter: the org module does the argon2id work before Dispatch, outside the
// write transaction.
func (c *commandCall) takePasswords() error {
	switch c.env.Name {
	case org.CmdSignIn, org.CmdSetupRoot, org.CmdCreateUser, org.CmdResetPassword, org.CmdChangePassword:
		if err := takeString(c.fields, "password", &c.password); err != nil {
			return err
		}
	}
	if c.env.Name == org.CmdChangePassword {
		return takeString(c.fields, "currentPassword", &c.current)
	}
	return nil
}

// takeString moves a payload field, if there, to dst.
func takeString(fields map[string]json.RawMessage, name string, dst *string) error {
	if raw, ok := fields[name]; ok && json.Unmarshal(raw, dst) != nil {
		return pipeline.Errorf(pipeline.CodeValidation, "%s must be a string", name)
	}
	delete(fields, name)
	return nil
}

// enterCommandOrg records root entering an organization before the command
// runs (FR-12). Commands on an organization name it as orgId.
func (a *api) enterCommandOrg(ctx context.Context, c *commandCall) error {
	raw, ok := c.fields["orgId"]
	if !ok || c.public {
		return nil
	}
	var orgID string
	if json.Unmarshal(raw, &orgID) != nil {
		return nil // no organization: the command's own check refuses it
	}
	return a.rootTrail.EnterSession(ctx, c.sess.info, orgID)
}

// setOwnedFields names the sessions in payloads, which the client may not: a
// fresh id for the commands that sign in, the current one for sign-out.
// Likewise it makes a new access token's secret: only its hash and hint go in,
// and the secret is returned once, in the answer.
func (c *commandCall) setOwnedFields() error {
	switch c.env.Name {
	case org.CmdSignIn, org.CmdSetupRoot:
		raw, hash, err := newSessionID()
		if err != nil {
			return err
		}
		c.made.session, c.made.sessionHash = raw, hash
		setOwned(c.fields, "sessionHash", hash)
	case org.CmdSignOut, org.CmdChangePassword:
		setOwned(c.fields, "sessionHash", c.sess.info.Hash)
	case org.CmdCreateAccessToken:
		raw, hash, hint, err := org.NewTokenSecret()
		if err != nil {
			return err
		}
		c.made.token = raw
		setOwned(c.fields, "tokenHash", hash)
		setOwned(c.fields, "prefixHint", hint)
	}
	return nil
}

// dispatchCommand runs the command. Signing in and changing one's password
// reserve an attempt with the rate limiter, then check the password, first.
// The context returned carries the outcome of the password work.
func (a *api) dispatchCommand(r *nethttp.Request, c *commandCall) (context.Context, json.RawMessage, error) {
	ctx, err := a.checkPassword(r.Context(), r, c.attempt, c.env.Name, c.fields, c.sess, c.password, c.current)
	if err != nil {
		return ctx, nil, err
	}
	switch c.env.Name {
	case org.CmdSetupRoot, org.CmdCreateUser, org.CmdResetPassword, org.CmdChangePassword:
		if ctx, err = org.PrepareNewPassword(ctx, c.password); err != nil {
			return ctx, nil, err
		}
	}
	if c.env.Payload, err = json.Marshal(c.fields); err != nil {
		return ctx, nil, err
	}
	res, err := a.d.Dispatch(ctx, c.env)
	return ctx, res, err
}

// commandAnswer is the body for a dispatched command: its result and, after a
// sign-in, the new session. It sets the cookies and ends the password attempt.
func (a *api) commandAnswer(ctx context.Context, w nethttp.ResponseWriter, r *nethttp.Request, c *commandCall, res json.RawMessage) (map[string]any, error) {
	out := map[string]any{"result": res}
	switch c.env.Name {
	case org.CmdSignIn, org.CmdSetupRoot:
		session, err := a.startSession(ctx, w, r, c, res)
		if err != nil {
			return nil, err
		}
		out["session"] = session
	case org.CmdSignOut:
		clearSessionCookie(w, r)
	case org.CmdChangePassword:
		c.attempt.succeed()
	case org.CmdCreateAccessToken:
		created, err := createdToken(res, c.made.token)
		if err != nil {
			return nil, err
		}
		out["result"] = created
	}
	return out, nil
}

// startSession ends a sign-in or the root setup: refused, or with the
// session's and the browser's cookies.
func (a *api) startSession(ctx context.Context, w nethttp.ResponseWriter, r *nethttp.Request, c *commandCall, res json.RawMessage) (sessionJSON, error) {
	var sr org.SessionResult
	if err := json.Unmarshal(res, &sr); err != nil {
		return sessionJSON{}, err
	}
	if !sr.Authenticated {
		c.attempt.fail()
		e := pipeline.Errorf(pipeline.CodeUnauthenticated, "username and password do not match")
		if sr.Reason != "" {
			e = e.WithDetails(map[string]any{"reason": sr.Reason})
		}
		return sessionJSON{}, e
	}
	c.attempt.succeed()
	if c.env.Name == org.CmdSetupRoot {
		org.DiscardSetupToken()
	}
	setSessionCookie(w, r, c.made.session)
	setBrowserCookie(w, r, sr.Username, c.attempt.browser.raw)
	return sessionJSON{
		User:      a.signedInUser(ctx, sr, c.made.sessionHash),
		CSRFToken: csrfToken(c.made.session),
	}, nil
}

// createdToken is the answer to a new access token: the only one with its
// secret. A replay created nothing, so there is no secret to show.
func createdToken(res json.RawMessage, secret string) (map[string]string, error) {
	var tr org.AccessTokenResult
	if err := json.Unmarshal(res, &tr); err != nil {
		return nil, err
	}
	created := map[string]string{"id": tr.ID, "name": tr.Name}
	if tr.Created {
		created["token"] = secret
	}
	return created, nil
}

// signedInUser is the new session's user for a sign-in response: the
// session is read back exactly as the next request reads it. Should that
// read fail, the response still names the user (the client reloads the
// session) and the failure is logged.
func (a *api) signedInUser(ctx context.Context, sr org.SessionResult, hash string) *userJSON {
	info, ok, err := a.org.Session(ctx, hash, a.now())
	if err == nil && ok {
		return sessionUser(info)
	}
	if err == nil {
		err = errors.New("new session not found")
	}
	a.log.WarnContext(ctx, "sign-in: reading the new session failed", slog.String("error", err.Error()))
	return &userJSON{ID: sr.UserID, Username: sr.Username, Root: sr.Root, ManagesUsers: sr.Root, CreatesOrgs: sr.Root}
}

// auditLimited records a rate-limited sign-in (an instance audit row with
// nothing identifying). Best effort: the refusal stands either way.
func (a *api) auditLimited(ctx context.Context) {
	if _, err := a.d.Dispatch(ctx, pipeline.Envelope{
		CommandID: uuid.NewV7().String(),
		Name:      org.CmdRecordSignInLimited,
		Payload:   json.RawMessage(`{}`),
	}); err != nil {
		a.log.WarnContext(ctx, "audit of a rate-limited sign-in failed", slog.String("error", err.Error()))
	}
}
