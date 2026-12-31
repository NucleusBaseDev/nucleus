// Package shared holds the small helpers that several modules need and that
// know nothing about any of them: id checks, error constructors and stored
// content conversions. It imports only pipeline and doc (AD-26). A rule that
// belongs to one module stays in that module, even when two look alike.
package shared

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"unicode"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Invalid is a `validation` error with details.reason.
func Invalid(reason, format string, args ...any) *pipeline.Error {
	return pipeline.Errorf(pipeline.CodeValidation, format, args...).WithDetails(map[string]any{"reason": reason})
}

// Conflict is a `conflict` error with details.reason.
func Conflict(reason, format string, args ...any) *pipeline.Error {
	return pipeline.Errorf(pipeline.CodeConflict, format, args...).WithDetails(map[string]any{"reason": reason})
}

// NotFound is the `not_found` error for a kind of item.
func NotFound(kind string) *pipeline.Error {
	return pipeline.Errorf(pipeline.CodeNotFound, "%s not found", kind)
}

// Trashed is the `trashed` error for a kind of item. It names the workspace
// and the trash unit, so a client can tell whether its user may restore it.
func Trashed(kind, workspaceID, unitID string) *pipeline.Error {
	return pipeline.Errorf(pipeline.CodeTrashed, "%s is in the trash", kind).
		WithDetails(map[string]any{"workspaceId": workspaceID, "trashUnitId": unitID})
}

// IDTaken is the `conflict` for a client-chosen id another item already has.
func IDTaken() *pipeline.Error { return Conflict("id_taken", "the id names another item") }

// IsUUIDv7 reports whether s is a lowercase UUIDv7, the form of every id.
// Block ids use the same form, so doc holds the one check.
func IsUUIDv7(s string) bool { return doc.IsBlockID(s) }

// CheckID refuses an id that is not a lowercase UUIDv7; field is the reason.
func CheckID(field, s string) error {
	if !IsUUIDv7(s) {
		return Invalid(field, "%s must be a lowercase UUIDv7", field)
	}
	return nil
}

// Absent reports whether a JSON field was left out or is null.
func Absent(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
}

// Invisible: whitespace and format (Cf) characters, trimmed from names.
func Invisible(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) }

// MaxContentBytes caps a page's or an issue description's canonical tree. A
// kept unsaved copy has the same cap, so that whatever a write accepts can be
// kept as a version too.
const MaxContentBytes = 2 << 20

// CanonicalContent validates a tree with doc.ParseJSON and returns its
// canonical JSON; an invalid tree is `validation` naming the node path, one
// over maxBytes `too_large`.
func CanonicalContent(raw json.RawMessage, maxBytes int) (json.RawMessage, error) {
	d, err := doc.ParseJSON(raw)
	if err != nil {
		var ve *doc.ValidationError
		if errors.As(err, &ve) {
			return nil, pipeline.Errorf(pipeline.CodeValidation, "content: %s", ve.Message).
				WithDetails(map[string]any{"reason": "content", "path": ve.Path})
		}
		return nil, err
	}
	return EncodeContent(d, maxBytes)
}

// PreparedJSON is a JSON tree's canonical form (or its error), computed before
// the write transaction by a command's Precompute. It is not part of the
// payload, so a command holds it in an unexported field.
type PreparedJSON struct {
	Done bool
	Tree json.RawMessage
	Err  error
}

// Prepare computes raw's canonical form; an absent raw stays unprepared. A
// large tree first waits for capacity, and ctx ending then is the result.
func (p *PreparedJSON) Prepare(ctx context.Context, raw json.RawMessage) {
	if Absent(raw) {
		return
	}
	p.Done = true
	release, err := doc.AcquireValidation(ctx, len(raw))
	if err != nil {
		p.Err = err
		return
	}
	defer release()
	p.Tree, p.Err = CanonicalContent(raw, MaxContentBytes)
}

// Canonical is the prepared canonical form of raw, or computes it.
func (p *PreparedJSON) Canonical(raw json.RawMessage) (json.RawMessage, error) {
	if p.Done {
		return p.Tree, p.Err
	}
	return CanonicalContent(raw, MaxContentBytes)
}

// EncodeContent is a valid tree's canonical JSON; over maxBytes is
// `too_large`.
func EncodeContent(d *doc.Doc, maxBytes int) (json.RawMessage, error) {
	b, err := doc.MarshalJSON(d)
	if err == nil && len(b) > maxBytes {
		return nil, pipeline.Errorf(pipeline.CodeTooLarge, "content is over %d bytes", maxBytes)
	}
	return b, err
}

type restoringKey struct{}

// RestoringStored marks ctx as putting back content the item held before, so
// that CheckHTMLBlocks lets it through.
func RestoringStored(ctx context.Context) context.Context {
	return context.WithValue(ctx, restoringKey{}, true)
}

// CheckHTMLBlocks refuses next, canonical content about to be stored in an
// item, as `too_large` (reason html_block) when it holds an HTML block over
// doc.MaxHTMLBlockBytes. A block that prev, the item's content before the
// write (nil for a new item), already holds unchanged may stay.
func CheckHTMLBlocks(ctx context.Context, prev, next json.RawMessage) error {
	if ctx.Value(restoringKey{}) != nil {
		return nil
	}
	over, err := doc.AddsOversizeHTML(prev, next)
	if err != nil {
		return err
	}
	if over {
		return pipeline.Errorf(pipeline.CodeTooLarge, "an HTML block is over %d bytes", doc.MaxHTMLBlockBytes).
			WithDetails(map[string]any{"reason": "html_block", "limit": doc.MaxHTMLBlockBytes})
	}
	return nil
}

// ToMarkdown is a stored tree's canonical Markdown.
func ToMarkdown(content json.RawMessage) (string, error) {
	d, err := doc.ParseJSON(content)
	if err != nil {
		return "", err
	}
	return doc.ToMarkdown(d), nil
}

// SectionDetails are the `stale_revision` details of a section write: the
// latest contentRevision, the section ref resolves to and its Markdown; or
// the whole content's Markdown when ref no longer resolves.
func SectionDetails(content json.RawMessage, rev int64, ref string) (map[string]any, error) {
	d, err := doc.ParseJSON(content)
	if err != nil {
		return nil, err
	}
	s, blocks, err := doc.ResolveSection(d, ref)
	if err != nil {
		return map[string]any{"contentRevision": rev, "markdown": doc.ToMarkdown(d)}, nil
	}
	return map[string]any{"contentRevision": rev, "section": s,
		"markdown": doc.ToMarkdown(&doc.Doc{SchemaVersion: doc.SchemaVersion, Content: blocks})}, nil
}
