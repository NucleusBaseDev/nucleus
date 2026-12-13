package issues

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Descriptions as Markdown (AD-8). The conversion itself is internal/doc's.

func bothDescriptions() error {
	return invalid("content", "give a description tree or markdown, not both")
}

// refs resolves the issue keys and page paths of written Markdown, inside the
// write transaction, to items the actor can read. Anything else stays
// unresolved.
type refs struct {
	ctx         context.Context
	p           Port
	actor       access.Actor
	orgID       string
	workspaceID string
	// issue is the issue whose description or comment is being written.
	issue string
	err   error // the first storage failure
}

func (r *refs) readable(kind, id string, ok bool, err error) (string, bool) {
	if err != nil {
		if r.err == nil {
			r.err = err
		}
		return "", false
	}
	if !ok || !access.CanRead(r.actor, access.Target{Kind: kind, ID: id, OrgID: r.orgID}) {
		return "", false
	}
	return id, true
}

// KnownFile implements doc.FileResolver: an attachment may name a file of
// this organization the writer may use in this issue (files.MayUse,
// AD-20). Any other id is dropped as unknown.
func (r *refs) KnownFile(id string) bool {
	exists, ok, err := files.MayUse(r.ctx, r.p, r.actor, r.orgID, files.Item{Kind: files.KindIssue, ID: r.issue}, id)
	if err != nil {
		if r.err == nil {
			r.err = err
		}
		return false
	}
	return exists && ok
}

// ResolveIssue implements doc.Resolver.
func (r *refs) ResolveIssue(key string) (string, bool) {
	id, ok, err := r.p.IssueIDByKey(r.ctx, key)
	return r.readable(KindIssue, id, ok, err)
}

// ResolvePage implements doc.Resolver.
func (r *refs) ResolvePage(path string) (string, bool) {
	id, ok, err := r.p.PageIDByPath(r.ctx, r.workspaceID, path)
	return r.readable("page", id, ok, err)
}

// ResolveSection implements doc.SectionResolver: a heading of a live page
// the actor can read.
func (r *refs) ResolveSection(pageID, ref string) (string, bool) {
	if !isUUIDv7(pageID) || !access.CanRead(r.actor, access.Target{Kind: "page", ID: pageID, OrgID: r.orgID}) {
		return "", false
	}
	content, ok, err := r.p.SectionPageContent(r.ctx, pageID)
	if err != nil {
		if r.err == nil {
			r.err = err
		}
		return "", false
	}
	if !ok {
		return "", false
	}
	d, err := doc.ParseJSON(content)
	if err != nil {
		return "", false
	}
	s, _, err := doc.ResolveSection(d, ref)
	return s.ID, err == nil
}

// fromMarkdown is the canonical tree of md as the new description (or a new
// comment) of issueID in place of old (nil for a new issue or comment),
// keeping the ids of unchanged blocks.
func fromMarkdown(ctx context.Context, p Port, a access.Actor, orgID, workspaceID, issueID string, old json.RawMessage, md string, warnings *[]string) (json.RawMessage, error) {
	var prev *doc.Doc
	if old != nil {
		var err error
		if pipeline.PreparingStoredSnapshot(ctx) {
			if err = doc.CheckJSONStructure(old); err != nil {
				return nil, err
			}
			return nil, pipeline.RequirePreparationWithSnapshot(ctx, old, doc.MaxPreparedOldBytes)
		}
		if prev, err = doc.ParsePreparedOld(ctx, old); err != nil {
			return nil, err
		}
	}
	if err := pipeline.RequirePreparation(ctx); err != nil {
		return nil, err
	}
	r := &refs{ctx: ctx, p: p, actor: a, orgID: orgID, workspaceID: workspaceID, issue: issueID}
	d, dropped, err := doc.ConvertPreparedWithWarnings(ctx, prev, md, r)
	*warnings = dropped
	if r.err != nil {
		return nil, r.err
	}
	if err != nil {
		return nil, markdownError(err)
	}
	return encodeDescription(d)
}

// encodeDescription is a valid tree's canonical JSON, within the content
// limit.
func encodeDescription(d *doc.Doc) (json.RawMessage, error) {
	b, err := doc.MarshalJSON(d)
	if err == nil && len(b) > MaxContentBytes {
		return nil, pipeline.Errorf(pipeline.CodeTooLarge, "content is over %d bytes", MaxContentBytes)
	}
	return b, err
}

// markdownError maps a conversion or section error to its AD-18 code.
func markdownError(err error) error {
	var ve *doc.ValidationError
	var se *doc.SectionError
	var te *doc.TaskError
	switch {
	case errors.Is(err, doc.ErrMarkdownTooLarge):
		return pipeline.Errorf(pipeline.CodeTooLarge, "markdown is over %d bytes", doc.MaxMarkdownBytes)
	case errors.Is(err, doc.ErrMarkdownTooComplex):
		return pipeline.Errorf(pipeline.CodeTooLarge, "markdown exceeds the conversion complexity limit").WithDetails(map[string]any{"reason": "markdown_complexity"})
	case errors.Is(err, doc.ErrIDMatchTooComplex):
		return pipeline.Errorf(pipeline.CodeTooLarge, "block ID matching exceeds the complexity limit").WithDetails(map[string]any{"reason": "block_matching_complexity"})
	case errors.Is(err, doc.ErrNotASection):
		return pipeline.Errorf(pipeline.CodeValidation, "markdown: %s", doc.ErrNotASection.Message).
			WithDetails(map[string]any{"reason": "section_heading"})
	case errors.As(err, &ve):
		return pipeline.Errorf(pipeline.CodeValidation, "markdown: %s", ve.Message).
			WithDetails(map[string]any{"reason": "markdown", "path": ve.Path})
	case errors.As(err, &se):
		reason := "section_missing"
		if se.Ambiguous {
			reason = "section_ambiguous"
		}
		return pipeline.Errorf(pipeline.CodeValidation, "%s", se.Error()).
			WithDetails(map[string]any{"reason": reason, "candidates": se.Candidates})
	case errors.As(err, &te):
		reason := "item_missing"
		if len(te.Unknown) == 0 {
			reason = "item_ambiguous"
		}
		return pipeline.Errorf(pipeline.CodeValidation, "%s", te.Error()).
			WithDetails(map[string]any{"reason": reason, "items": te.Items})
	}
	return err
}

// sectionDetails are the `stale_revision` details of a section write: the
// latest contentRevision, the section ref resolves to and its Markdown; or
// the whole description's Markdown when ref no longer resolves.
func sectionDetails(content json.RawMessage, rev int64, ref string) (map[string]any, error) {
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

// toMarkdown is a stored tree's canonical Markdown.
func toMarkdown(content json.RawMessage) (string, error) {
	d, err := doc.ParseJSON(content)
	if err != nil {
		return "", err
	}
	return doc.ToMarkdown(d), nil
}
