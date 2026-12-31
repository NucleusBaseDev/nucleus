package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"uuid"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// What the tools share: their definitions, strict arguments, dispatching a
// command as the token's agent actor, and byte-budgeted pages.

// Dispatcher runs commands (pipeline.Dispatcher).
type Dispatcher interface {
	Dispatch(ctx context.Context, env pipeline.Envelope) (json.RawMessage, error)
}

// call is one authenticated tool call.
type call struct {
	token  org.TokenInfo
	client string
	// agent is the identifier the agent gave itself, "" for none.
	agent string
}

// ---- definitions ------------------------------------------------------------

// param is one argument of a tool's input schema.
type param struct {
	name     string
	schema   map[string]any
	required bool
}

func typed(kind, name, description string) param {
	return param{name: name, schema: map[string]any{"type": kind, "description": description}}
}

func text(name, description string) param    { return typed("string", name, description) }
func number(name, description string) param  { return typed("integer", name, description) }
func boolean(name, description string) param { return typed("boolean", name, description) }

// enum is a string argument limited to values.
func enum(name, description string, values []string) param {
	p := text(name, description)
	p.schema["enum"] = values
	return p
}

func required(p param) param {
	p.required = true
	return p
}

// Arguments that many tools take.
var (
	orgIDParam        = required(text("orgId", "organization id, from org_list"))
	workspaceIDParam  = required(text("workspaceId", "workspace id, from org_list"))
	projectIDParam    = required(text("projectId", "project id, from org_list"))
	keyParam          = required(text("key", "issue key, such as BLD-3"))
	folderIDParam     = required(text("folderId", "folder id"))
	pageIDParam       = required(text("pageId", "page id"))
	baseRevisionParam = required(number("baseContentRevision", "the contentRevision your change is based on"))
	cursorParam       = text("cursor", "nextCursor of the previous page; omit for the first page")
)

// effect is what a tool does, for its annotations.
type effect int

const (
	reads effect = iota
	// adds creates or links: nothing is replaced.
	adds
	// changes replaces something already there.
	changes
)

func objectSchema(params []param) map[string]any {
	properties, need := map[string]any{}, []string{}
	for _, p := range params {
		properties[p.name] = p.schema
		if p.required {
			need = append(need, p.name)
		}
	}
	s := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(need) > 0 {
		s["required"] = need
	}
	return s
}

// badArguments is the refusal of arguments that are not what the tool takes.
func badArguments(format string, args ...any) error {
	return shared.Invalid("arguments", format, args...)
}

// arguments decodes a call's arguments into v: one JSON object with no
// unknown field and every required one present.
func arguments(raw json.RawMessage, params []param, v any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := strictJSON(raw, v); err != nil {
		return badArguments("arguments do not match the tool's input schema: %v", err)
	}
	var given map[string]json.RawMessage
	if err := json.Unmarshal(raw, &given); err != nil {
		return badArguments("arguments must be a JSON object")
	}
	for _, p := range params {
		if g, ok := given[p.name]; p.required && (!ok || string(bytes.TrimSpace(g)) == "null") {
			return badArguments("argument %s is required", p.name)
		}
	}
	return nil
}

// add registers a tool whose arguments decode into A.
func add[A any](s *sdk.Server, name, title, description string, e effect, params []param,
	h func(ctx context.Context, c call, in A) (any, error)) {
	no, yes := false, true
	notes := &sdk.ToolAnnotations{OpenWorldHint: &no}
	switch e {
	case reads:
		notes.ReadOnlyHint, notes.IdempotentHint = true, true
	case adds:
		notes.DestructiveHint = &no
	case changes:
		notes.DestructiveHint = &yes
	}
	schema, err := json.Marshal(objectSchema(params))
	if err != nil {
		panic(err)
	}
	t := &sdk.Tool{Name: name, Title: title, Description: description, InputSchema: json.RawMessage(schema), Annotations: notes}
	s.AddTool(t, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		token, ok := tokenFrom(ctx)
		if !ok {
			return toolError(pipeline.Errorf(pipeline.CodeUnauthenticated, "no access token")), nil
		}
		var in A
		if err := arguments(req.Params.Arguments, params, &in); err != nil {
			return toolError(err), nil
		}
		return toolResult(h(ctx, call{token: token, client: clientName(req), agent: agentFrom(ctx)}, in)), nil
	})
}

// ---- writes -----------------------------------------------------------------

// dispatch runs a command as the call's agent actor, with a fresh command id
// (AD-13), and decodes its result into out.
func (a *adapter) dispatch(ctx context.Context, c call, name string, payload map[string]any, out any) error {
	return a.dispatchAs(ctx, c, uuid.NewV7().String(), name, payload, out)
}

// dispatchAs is dispatch under a command id: the same id and payload again
// return the first result and write nothing (AD-13).
func (a *adapter) dispatchAs(ctx context.Context, c call, commandID, name string, payload map[string]any, out any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	res, err := a.d.Dispatch(ctx, pipeline.Envelope{
		CommandID: commandID, Name: name, Payload: b, Actor: c.token.Actor(c.client, c.agent),
	})
	if err != nil {
		return err
	}
	return json.Unmarshal(res, out)
}

// entityID is the caller's id for the item a create makes, so a repeated call
// makes nothing new (AD-13), or a fresh one.
func entityID(given string) string {
	if given != "" {
		return given
	}
	return uuid.NewV7().String()
}

// ---- pages of results -------------------------------------------------------

const (
	// listBudget is the most bytes of entries one page of a list takes.
	listBudget = 32 << 10
	// folderReadBudget is the same for the Markdown of a folder's pages.
	folderReadBudget = 64 << 10
)

// budget counts a page's entries against its bytes. A page always takes at
// least one entry, however big.
type budget struct{ size, limit, entries int }

func (b *budget) take(v any) bool {
	n := jsonLen(v)
	if b.entries > 0 && b.size+n > b.limit {
		return false
	}
	b.size += n
	b.entries++
	return true
}

func encodeCursor(v any) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}

func staleCursor() error {
	return pipeline.Errorf(pipeline.CodeValidation,
		"cursor is not one this tool returned for these arguments, or what it points at is gone; call again without a cursor").
		WithDetails(map[string]any{"reason": "cursor"})
}

// readCursor decodes a non-empty cursor into v.
func readCursor(s string, v any) error {
	if len(s) > maxCursorLen {
		return staleCursor()
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || strictJSON(b, v) != nil {
		return staleCursor()
	}
	return nil
}
