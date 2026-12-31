package mcp

import (
	"context"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The HTTP envelope of /mcp (AD-33): Origin, then the bearer token. Session
// cookies are never read here.

type ctxKey int

const (
	tokenKey ctxKey = 1
	agentKey ctxKey = 2
)

// AgentHeader is the request header an agent names itself in, such as "Claude
// Code on MACHINE-A". Agents on several computers may share one token and
// report the same client name, so only this tells them apart. The agent
// reports it about itself: it is a label on its claims, and gives no rights.
const AgentHeader = "Nucleus-Agent"

// tokenFrom is the request's authenticated token. The context reaches tool
// handlers through the SDK.
func tokenFrom(ctx context.Context) (org.TokenInfo, bool) {
	t, ok := ctx.Value(tokenKey).(org.TokenInfo)
	return t, ok
}

// agentFrom is the identifier in the request's AgentHeader, "" without one.
func agentFrom(ctx context.Context) string {
	s, _ := ctx.Value(agentKey).(string)
	return s
}

// lastUsedEvery is how stale a token's stored last use must be before another
// is recorded (the sink applies the same limit to what is not yet written).
const lastUsedEvery = time.Minute

func (a *adapter) authenticate(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if !ownOrigin(r, a.origin) {
			writeJSON(w, nethttp.StatusForbidden, `{"code":"forbidden","message":"origin not allowed"}`)
			return
		}
		// A token in a URL leaks into histories and proxy logs: refused even
		// when the request also carries a valid header.
		if tokenInURL(r.URL.RawQuery) {
			unauthenticated(w)
			return
		}
		raw, ok := bearer(r.Header)
		if !ok {
			unauthenticated(w)
			return
		}
		t, ok, err := a.org.Token(r.Context(), raw)
		if err != nil {
			a.log.ErrorContext(r.Context(), "mcp: token lookup failed",
				slog.String("request_id", pipeline.RequestID(r.Context())), slog.String("error", err.Error()))
			writeJSON(w, nethttp.StatusServiceUnavailable, `{"code":"unavailable","message":"internal error"}`)
			return
		}
		if !ok {
			unauthenticated(w)
			return
		}
		if now := a.now(); a.used != nil && (t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) >= lastUsedEvery) {
			a.used.TokenUsed(t.ID, now)
		}
		// The credentials go no further than this.
		ctx := context.WithValue(r.Context(), tokenKey, t)
		r = r.Clone(context.WithValue(ctx, agentKey, r.Header.Get(AgentHeader)))
		r.Header.Del("Authorization")
		r.Header.Del("Cookie")
		next.ServeHTTP(w, r)
	})
}

// unauthenticated is the bare 401: it says nothing about why, or about any
// content, user or organization.
func unauthenticated(w nethttp.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeJSON(w, nethttp.StatusUnauthorized, `{"code":"unauthenticated"}`)
}

func writeJSON(w nethttp.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// ownOrigin reports whether the request has no Origin header, or exactly the
// server's own origin: https when the connection is TLS, else http, and the
// requested host. origin, when set, gives the scheme and host instead (the
// HTTP adapter's trusted-proxy view).
func ownOrigin(r *nethttp.Request, origin func(*nethttp.Request) (bool, string)) bool {
	values, present := r.Header["Origin"]
	if !present {
		return true
	}
	secure, host := r.TLS != nil, r.Host
	if origin != nil {
		secure, host = origin(r)
	}
	if len(values) != 1 || host == "" {
		return false
	}
	scheme, port := "http", ":80"
	if secure {
		scheme, port = "https", ":443"
	}
	// An origin omits its scheme's default port; a Host header may not.
	return strings.EqualFold(strings.TrimSuffix(values[0], port), scheme+"://"+strings.TrimSuffix(host, port))
}

// tokenInURL reports whether the query string carries a credential: "nuc_"
// anywhere once decoded, or a token or access_token parameter. A query that
// cannot be decoded cannot be cleared, so it counts.
func tokenInURL(rawQuery string) bool {
	if rawQuery == "" {
		return false
	}
	decoded, err := url.QueryUnescape(rawQuery)
	if err != nil || strings.Contains(strings.ToLower(decoded), org.TokenPrefix) {
		return true
	}
	for _, pair := range strings.FieldsFunc(rawQuery, func(r rune) bool { return r == '&' || r == ';' }) {
		name, _, _ := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(name)
		if err != nil || strings.EqualFold(name, "token") || strings.EqualFold(name, "access_token") {
			return true
		}
	}
	return false
}

// bearer is the token of the request's one `Authorization: Bearer nuc_…`
// header.
func bearer(h nethttp.Header) (string, bool) {
	values := h.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || !strings.HasPrefix(token, org.TokenPrefix) {
		return "", false
	}
	return token, true
}
