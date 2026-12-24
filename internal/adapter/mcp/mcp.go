// Package mcp is the thin MCP adapter: /mcp serves the Model Context
// Protocol over streamable HTTP in stateless mode (AD-18) with the official
// Go SDK. Every request authenticates with an access token (AD-33) and acts
// as an agent for the token's user, labelled "User (Client)". Tools wrap the
// modules' commands and queries; there is no domain logic and no SQL here.
//
// The tools are org_list, the kb_ tools (kb.go; page templates are
// kb_list_templates, kb_set_template and kb_create_page's templateId), the issue_ tools
// (issues.go), file_upload (files.go) and the trash tools (trash.go). None changes a member, adds or
// removes a Non-AI tag, removes an AI tag or deletes an item permanently (AD-14).
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"runtime/debug"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/search"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// LastUsed receives access-token use for the AD-30 side-effect sink.
type LastUsed interface {
	TokenUsed(tokenID string, at time.Time)
}

// Config wires the adapter.
type Config struct {
	Logger *slog.Logger
	// Dispatcher runs the writes.
	Dispatcher Dispatcher
	// Org resolves access tokens and reads organizations.
	Org *org.Reader
	// KB, Issues and Links read the knowledge base, projects and issues, and
	// links.
	KB     *kb.Reader
	Issues *issues.Reader
	Links  *links.Reader
	// Search searches an organization.
	Search *search.Reader
	// History reads workspace activity.
	History *history.Reader
	// Settings reads the settings cascade.
	Settings *settings.CascadeReader
	// Uploader takes file uploads (file_upload); optional.
	Uploader *files.Uploader
	// Used receives token use; optional.
	Used LastUsed
	// Version is the build version the server reports to clients.
	Version string
	// Now is the clock (tests); default time.Now.
	Now func() time.Time
	// Origin is the request's scheme security and host for the Origin check
	// (the HTTP adapter's RequestOrigin, which honours trusted proxies);
	// nil uses the connection's own.
	Origin func(*nethttp.Request) (secure bool, host string)
}

// maxBody caps a request body. It is well above the 4 MiB a write's Markdown
// may have, so oversized Markdown is answered `too_large` rather than cut off
// at the transport, and a bulk create has room; and a file_upload of a 25 MB
// file (about 34 MB as base64) fits. Larger upload limits apply to the web
// API only.
const maxBody = 48 << 20

// protocolVersions are the revisions served (AD-18). A client asking for an
// older one negotiates 2025-11-25.
var protocolVersions = []string{"2026-07-28", "2025-11-25"}

const methodCallTool = "tools/call"

type adapter struct {
	d        Dispatcher
	org      *org.Reader
	kb       *kb.Reader
	issues   *issues.Reader
	links    *links.Reader
	search   *search.Reader
	history  *history.Reader
	settings *settings.CascadeReader
	uploader *files.Uploader
	used     LastUsed
	trail    *org.RootTrail
	log      *slog.Logger
	now      func() time.Time
	origin   func(*nethttp.Request) (bool, string)
}

// New returns the handler of /mcp. Mount it behind the setup gate.
func New(cfg Config) nethttp.Handler {
	a := &adapter{d: cfg.Dispatcher, org: cfg.Org, kb: cfg.KB, issues: cfg.Issues, links: cfg.Links, search: cfg.Search,
		history: cfg.History, settings: cfg.Settings, uploader: cfg.Uploader, used: cfg.Used, log: cfg.Logger, now: cfg.Now, origin: cfg.Origin,
		trail: org.NewRootTrail(cfg.Dispatcher)}
	if a.log == nil {
		a.log = slog.New(slog.DiscardHandler)
	}
	if a.now == nil {
		a.now = time.Now
	}
	version := cfg.Version
	if version == "" {
		version = "dev"
	}
	// One server for every request: what differs between requests (the
	// token) travels in the request's context.
	s := sdk.NewServer(&sdk.Implementation{Name: "nucleus", Title: "Nucleus", Version: version}, &sdk.ServerOptions{
		SupportedProtocolVersions: protocolVersions,
		// Tools only, without listChanged: nothing to notify, so no
		// long-lived stream ever holds up a shutdown.
		Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}},
	})
	s.AddTool(orgListTool, a.orgList)
	a.addKBTools(s)
	a.addIssueTools(s)
	a.addOrderTools(s)
	a.addCommentTools(s)
	a.addActivityTools(s)
	a.addTrashTools(s)
	a.addSettingsTools(s)
	a.addCatalogTools(s)
	a.addSearchTools(s)
	a.addFileTools(s)
	s.AddReceivingMiddleware(a.observe)
	s.AddReceivingMiddleware(a.rootEntry)
	// The SDK's localhost DNS-rebinding protection stays on.
	h := sdk.NewStreamableHTTPHandler(func(*nethttp.Request) *sdk.Server { return s },
		&sdk.StreamableHTTPOptions{Stateless: true, MaxRequestBodyBytes: maxBody})
	return a.authenticate(h)
}

// clientName is the client's self-reported name: the request's `_meta`
// (2026-07-28), else the initialize parameters; "" when neither has one.
func clientName(req sdk.Request) string {
	if r, ok := req.(interface{ ClientInfo() *sdk.Implementation }); ok {
		if info := r.ClientInfo(); info != nil {
			return info.Name
		}
	}
	return ""
}

// observe recovers panics in any MCP method and writes one log line per tool
// call: tool, actor and outcome, never arguments or the token. A panic or an
// error from a tool reaches the client as an AD-18 error.
func (a *adapter) observe(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (res sdk.Result, err error) {
		start := time.Now()
		var cause string
		defer func() {
			if v := recover(); v != nil {
				a.log.ErrorContext(ctx, "panic",
					slog.String("request_id", pipeline.RequestID(ctx)),
					slog.String("method", method),
					slog.Any("panic", v),
					slog.String("stack", string(debug.Stack())),
				)
				if method == methodCallTool {
					res, err = toolError(errors.New("panic")), nil
				} else {
					res, err = nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "internal error"}
				}
				cause = "panic"
			}
			if method != methodCallTool {
				return
			}
			outcome := "ok"
			if err != nil {
				// The SDK refused the call itself, such as an unknown tool.
				outcome = string(pipeline.CodeValidation)
			} else if r, ok := res.(*sdk.CallToolResult); ok && r.IsError {
				outcome = string(pipeline.CodeUnavailable)
				if e, ok := r.StructuredContent.(*pipeline.Error); ok {
					outcome = string(e.Code)
				}
				// Only an internal failure's cause is logged: other messages
				// may quote what the client sent.
				if c := r.GetError(); c != nil && cause == "" && outcome == string(pipeline.CodeUnavailable) {
					cause = c.Error()
				}
			}
			attrs := []slog.Attr{
				slog.String("request_id", pipeline.RequestID(ctx)),
				slog.String("tool", toolName(req)),
			}
			if t, ok := tokenFrom(ctx); ok {
				actor := t.Actor(clientName(req))
				attrs = append(attrs, slog.String("actor_id", actor.UserID), slog.String("actor_label", actor.Label()))
			}
			attrs = append(attrs, slog.String("outcome", outcome), slog.Int64("duration_ms", time.Since(start).Milliseconds()))
			if cause != "" {
				attrs = append(attrs, slog.String("error", cause))
			}
			a.log.LogAttrs(ctx, slog.LevelInfo, "mcp tool", attrs...)
		}()
		return next(ctx, method, req)
	}
}

// rootEntry records root's token entering the organization a tool call
// names, before the tool runs and answers (FR-12). If the record cannot be
// written, the call fails.
func (a *adapter) rootEntry(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		if method != methodCallTool {
			return next(ctx, method, req)
		}
		t, ok := tokenFrom(ctx)
		p, isCall := req.GetParams().(*sdk.CallToolParamsRaw)
		if ok && t.Root && isCall && p != nil && len(p.Arguments) > 0 {
			var args struct {
				OrgID string `json:"orgId"`
			}
			if json.Unmarshal(p.Arguments, &args) == nil {
				if err := a.trail.EnterToken(ctx, t, args.OrgID); err != nil {
					return toolError(err), nil
				}
			}
		}
		return next(ctx, method, req)
	}
}

// toolName is the called tool's name, cut short: it is client input.
func toolName(req sdk.Request) string {
	p, ok := req.GetParams().(*sdk.CallToolParamsRaw)
	if !ok || p == nil {
		return ""
	}
	return p.Name[:min(len(p.Name), 64)]
}

// toolResult renders a tool's outcome as a tool result: the value as
// structured content (and the same JSON as text), or an AD-18 error.
func toolResult(v any, err error) *sdk.CallToolResult {
	if err != nil {
		return toolError(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return toolError(err)
	}
	return &sdk.CallToolResult{
		Content:           []sdk.Content{&sdk.TextContent{Text: string(b)}},
		StructuredContent: json.RawMessage(b),
	}
}

// toolError is err as the AD-18 `{code, message, details}` structured tool
// result. An error that is not an AD-18 one reads as `unavailable`; its cause
// stays on the server, for the log.
func toolError(err error) *sdk.CallToolResult {
	e := pipeline.AsError(err)
	b, merr := json.Marshal(e)
	if merr != nil {
		e = &pipeline.Error{Code: pipeline.CodeUnavailable, Message: "internal error"}
		b, _ = json.Marshal(e)
	}
	r := &sdk.CallToolResult{
		Content:           []sdk.Content{&sdk.TextContent{Text: string(b)}},
		StructuredContent: e,
	}
	r.SetError(err) // marks IsError; the content above is kept
	return r
}
