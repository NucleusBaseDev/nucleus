package issues

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// DescriptionPort is the storage of issue descriptions.
type DescriptionPort interface {
	// Description reads a live issue's description and content revision.
	Description(ctx context.Context, id string) (json.RawMessage, int64, bool, error)
	SetDescription(ctx context.Context, id string, content json.RawMessage) error
	// RefPort reads uploaded files and what refers to them, for the
	// write-time file reference check (AD-20).
	files.RefPort
}

// FieldCriteria is the changed field of ticked acceptance criteria. Its values
// are how many were ticked before and after.
const FieldCriteria = "criteria"

// descriptionCmd is what the commands that write a description share.
type descriptionCmd struct {
	orgCmd

	// counted is the criteria of the new description, nil when they weren't
	// counted ahead of the write transaction.
	counted *Criteria
	// fields are the changed fields, when they are not the description alone.
	fields []string
}

// ActivityFields tells ticked criteria from a changed text.
func (c *descriptionCmd) ActivityFields() []string {
	if c.fields == nil {
		return []string{"description"}
	}
	return c.fields
}

// recordTicks records how many acceptance criteria are ticked when that is
// what changed: with a criterion more or less, the numbers don't say it. It
// takes no validation slot, since a command that holds one may be waiting for
// this transaction.
func (c *descriptionCmd) recordTicks(stored, content json.RawMessage) {
	var was, is Criteria
	var err error
	// A tree that can't be read has no criteria here, as in countCriteria.
	if was.Done, was.Total, err = doc.CountStoredTaskItems(stored, DefaultCriteriaSection); err != nil || was.Total == 0 {
		return
	}
	if c.counted != nil {
		is = *c.counted
	} else if is.Done, is.Total, err = doc.CountStoredTaskItems(content, DefaultCriteriaSection); err != nil {
		return
	}
	if was.Total != is.Total || was.Done == is.Done {
		return
	}
	c.RecordChange(FieldCriteria, pipeline.TextValue(strconv.Itoa(was.Done)), pipeline.TextValue(strconv.Itoa(is.Done)))
	c.fields = []string{"description", FieldCriteria}
	if only, err := doc.OnlyTicksDiffer(stored, content, DefaultCriteriaSection); err == nil && only {
		c.fields = []string{FieldCriteria}
	}
}

// ---- issues.UpdateDescription -----------------------------------------------

// UpdateDescription replaces an issue's description, with a tree or with
// Markdown (which keeps the ids of unchanged blocks, AD-8). It is a strict
// content write with the kb.UpdatePageContent rules (AD-10, AD-12): the
// pipeline's revision check refuses an old BaseContentRevision with
// `stale_revision` carrying the latest contentRevision and content (as
// Markdown for a Markdown write), before the handler runs; the same tree
// again bumps nothing.
type UpdateDescription struct {
	descriptionCmd
	IssueID             string          `json:"issueId"`
	BaseContentRevision int64           `json:"baseContentRevision"`
	Content             json.RawMessage `json:"content,omitempty"`
	// Markdown is the description as Markdown, instead of Content.
	Markdown *string `json:"markdown,omitempty"`

	json shared.PreparedJSON
}

// Precompute validates a JSON description, and counts its criteria, before the
// write transaction, so a slow parse holds no write lock.
func (c *UpdateDescription) Precompute(ctx context.Context) {
	if c.Markdown != nil {
		return
	}
	c.json.Prepare(ctx, c.Content)
	if c.json.Tree == nil {
		return
	}
	// Without a count, the handler makes it.
	if n, err := countCriteria(ctx, c.json.Tree); err == nil {
		c.counted = &n
	}
}

func (c *UpdateDescription) Action() string        { return CmdUpdateDescription }
func (c *UpdateDescription) Target() access.Target { return c.target(KindIssue, c.IssueID) }
func (c *UpdateDescription) ContentBase() (pipeline.ItemRef, int64) {
	return pipeline.ItemRef{Kind: KindIssue, ID: c.IssueID}, c.BaseContentRevision
}
func (c *UpdateDescription) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindIssue }

func updateDescription(ctx context.Context, tx pipeline.Tx, a access.Actor, c *UpdateDescription) (any, error) {
	var content json.RawMessage
	var err error
	switch {
	case c.Markdown != nil && !shared.Absent(c.Content):
		return nil, bothDescriptions()
	case c.Markdown == nil && shared.Absent(c.Content):
		return nil, shared.Invalid("content", "content is required")
	case c.Markdown == nil:
		if content, err = c.json.Canonical(c.Content); err != nil {
			return nil, err
		}
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	stored, _, _, err := p.Description(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	var warnings []string
	if c.Markdown != nil {
		pr, err := liveProject(ctx, p, i.ProjectID)
		if err != nil {
			return nil, err
		}
		if content, err = fromMarkdown(ctx, p, a, c.OrgID, pr.WorkspaceID, i.ID, stored, *c.Markdown, &warnings); err != nil {
			return nil, err
		}
	}
	return c.store(ctx, p, a, i.ID, stored, content, warnings)
}

// checkContent refuses a description or comment tree that adds an oversize
// HTML block (shared.CheckHTMLBlocks) or refers to a file the actor may not
// use (files.CheckRefs, AD-20); prev is the description before the write, nil
// for a new issue or comment.
func checkContent(ctx context.Context, p files.RefPort, a access.Actor, orgID, issueID string, prev, next json.RawMessage) error {
	if err := shared.CheckHTMLBlocks(ctx, prev, next); err != nil {
		return err
	}
	return files.CheckRefs(ctx, p, a, orgID, files.Item{Kind: files.KindIssue, ID: issueID}, prev, next)
}

// ---- issues.UpdateDescriptionSection ----------------------------------------

// StandardSections are the sections of an issue description in their
// standard order. A missing one written by UpdateDescriptionSection is placed
// before the first standard section that follows it.
var StandardSections = []string{"Problem", "Goal", "Steps to reproduce", "Expected behaviour", "Acceptance criteria",
	"Out of scope", "Agent notes", "Outcome"}

// DefaultCriteriaSection is the section CheckCriteria ticks in by default.
const DefaultCriteriaSection = "Acceptance criteria"

// UpdateDescriptionSection replaces one section of an issue's description
// (AD-31) with Markdown, as kb.UpdatePageSection does for a page: empty
// Markdown deletes it, otherwise it must start with a heading, and blocks
// outside it keep their ids and bytes. A section that is missing is added:
// before the first standard section (StandardSections) that follows it, else
// at the end. It is a strict content write on the whole description (AD-10,
// AD-12): a stale base is refused with the latest contentRevision and the
// section's Markdown.
type UpdateDescriptionSection struct {
	descriptionCmd
	IssueID             string `json:"issueId"`
	BaseContentRevision int64  `json:"baseContentRevision"`
	Section             string `json:"section"`
	Markdown            string `json:"markdown"`
}

func (c *UpdateDescriptionSection) Action() string        { return CmdUpdateDescriptionSection }
func (c *UpdateDescriptionSection) Target() access.Target { return c.target(KindIssue, c.IssueID) }
func (c *UpdateDescriptionSection) ContentBase() (pipeline.ItemRef, int64) {
	return pipeline.ItemRef{Kind: KindIssue, ID: c.IssueID}, c.BaseContentRevision
}
func (c *UpdateDescriptionSection) ChangesContent(item pipeline.ItemRef) bool {
	return item.Kind == KindIssue
}

func updateDescriptionSection(ctx context.Context, tx pipeline.Tx, a access.Actor, c *UpdateDescriptionSection) (any, error) {
	if strings.TrimSpace(c.Section) == "" {
		return nil, shared.Invalid("section", "section is required")
	}
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	pr, err := liveProject(ctx, p, i.ProjectID)
	if err != nil {
		return nil, err
	}
	stored, _, _, err := p.Description(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	if err := pipeline.RequirePreparation(ctx); err != nil {
		return nil, err
	}
	d, err := doc.ParseJSON(stored)
	if err != nil {
		return nil, err
	}
	r := &refs{ctx: ctx, p: p, actor: a, orgID: c.OrgID, workspaceID: pr.WorkspaceID, issue: i.ID}
	next, warnings, err := doc.ReplaceSection(ctx, d, c.Section, c.Markdown, r)
	var se *doc.SectionError
	// Only a missing section named by its heading text is added: a block id
	// or a path that names nothing is an error.
	ref := strings.TrimSpace(c.Section)
	byName := !doc.IsBlockID(strings.ToLower(ref)) && !strings.Contains(ref, ">")
	if errors.As(err, &se) && !se.Ambiguous && byName && strings.TrimSpace(c.Markdown) != "" {
		next, warnings, err = doc.InsertSection(ctx, d, standardPosition(d, c.Section), c.Markdown, r)
	}
	if r.err != nil {
		return nil, r.err
	}
	if err != nil {
		return nil, markdownError(err)
	}
	content, err := shared.EncodeContent(next, shared.MaxContentBytes)
	if err != nil {
		return nil, err
	}
	return c.store(ctx, p, a, i.ID, stored, content, warnings)
}

// store writes a changed description; the same tree again bumps nothing.
func (c *descriptionCmd) store(ctx context.Context, p DescriptionPort, a access.Actor, issueID string, stored, content json.RawMessage, warnings []string) (any, error) {
	if bytes.Equal(stored, content) {
		return contentResult{issueID, &c.ContentWrites, warnings}, nil
	}
	if err := checkContent(ctx, p, a, c.OrgID, issueID, stored, content); err != nil {
		return nil, err
	}
	if err := p.SetDescription(ctx, issueID, content); err != nil {
		return nil, err
	}
	c.recordTicks(stored, content)
	c.changed(KindIssue, issueID)
	c.Wrote(pipeline.ItemRef{Kind: KindIssue, ID: issueID}, content)
	return contentResult{issueID, &c.ContentWrites, warnings}, nil
}

// standardPosition is where a missing section named ref goes: before the
// first standard section after it that d has, else at the end.
func standardPosition(d *doc.Doc, ref string) doc.Position {
	name := strings.Join(strings.Fields(ref), " ")
	k := -1
	for j, s := range StandardSections {
		if strings.EqualFold(s, name) || strings.EqualFold(name, "Expected behavior") && s == "Expected behaviour" {
			k = j
		}
	}
	if k < 0 {
		return doc.Position{After: doc.End}
	}
	for _, next := range StandardSections[k+1:] {
		if s, _, err := doc.ResolveSection(d, next); err == nil {
			return doc.Position{Before: s.ID}
		}
	}
	return doc.Position{After: doc.End}
}

// ---- issues.CheckCriteria ---------------------------------------------------

// MaxCriteria caps the task items one CheckCriteria names.
const MaxCriteria = 100

// CheckCriteria ticks or unticks task items of an issue's description: by
// number among the task items of Section (default DefaultCriteriaSection, or
// the whole description when it has no such section), or by text. It names
// no base revision and the last write wins: an explicit AD-12 exception, a
// targeted toggle applied to the latest tree in the write transaction. Items
// already in the wanted state change nothing, and then nothing is bumped. In
// a choose-one list a ticked item takes the place of the one ticked before.
type CheckCriteria struct {
	descriptionCmd
	IssueID string        `json:"issueId"`
	Section string        `json:"section,omitempty"`
	Items   []doc.TaskRef `json:"items"`
	Checked bool          `json:"checked"`
}

func (c *CheckCriteria) Action() string                            { return CmdCheckCriteria }
func (c *CheckCriteria) Target() access.Target                     { return c.target(KindIssue, c.IssueID) }
func (c *CheckCriteria) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindIssue }

func checkCriteria(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CheckCriteria) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	switch {
	case len(c.Items) == 0:
		return nil, shared.Invalid("items", "name at least one item")
	case len(c.Items) > MaxCriteria:
		return nil, shared.Invalid("items", "at most %d items", MaxCriteria)
	}
	for _, it := range c.Items {
		if it.N < 0 || it.N == 0 && strings.TrimSpace(it.Text) == "" {
			return nil, shared.Invalid("items", "name each item by its number (from 1) or its text")
		}
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	stored, _, _, err := p.Description(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	d, err := doc.ParseJSON(stored)
	if err != nil {
		return nil, err
	}
	section := c.Section
	if strings.TrimSpace(section) == "" {
		section = DefaultCriteriaSection
		var se *doc.SectionError
		if _, _, err := doc.ResolveSection(d, section); errors.As(err, &se) && !se.Ambiguous {
			section = ""
		}
	}
	changed, err := doc.SetTaskItems(d, section, c.Items, c.Checked)
	var ve *doc.ValidationError
	if errors.As(err, &ve) {
		return nil, shared.Invalid("choose_one", "%s", ve.Message)
	}
	if err != nil {
		return nil, markdownError(err)
	}
	if !changed {
		return contentResult{i.ID, &c.ContentWrites, nil}, nil
	}
	if err := doc.Validate(d); err != nil {
		return nil, err
	}
	content, err := shared.EncodeContent(d, shared.MaxContentBytes)
	if err != nil {
		return nil, err
	}
	return c.store(ctx, p, a, i.ID, stored, content, nil)
}
