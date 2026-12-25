package issues

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- issues.CreateIssues ----------------------------------------------------

// NewIssue is one item of CreateIssues. ClientID is the caller's own name for
// it, used only to map results and errors to items.
type NewIssue struct {
	ClientID string  `json:"clientId,omitempty"`
	Title    string  `json:"title"`
	Status   string  `json:"status,omitempty"` // a status name or id
	Type     string  `json:"type,omitempty"`   // a type name or id
	Priority string  `json:"priority,omitempty"`
	Markdown *string `json:"markdown,omitempty"`
	// Parent is an existing issue of the project, by key or id (FR-42).
	Parent string `json:"parent,omitempty"`
}

// CreateIssues creates up to MaxBatch issues in a project in one atomic write
// (AD-18): each item runs issues.CreateIssue as a sub-command, and the batch
// is made whole or not at all. Keys follow item order. An item's issue id is
// derived from the command id and its index (AD-13). Items do not reference
// each other.
type CreateIssues struct {
	orgCmd
	ProjectID string     `json:"projectId"`
	Issues    []NewIssue `json:"issues"`
}

func (c *CreateIssues) Action() string        { return CmdCreateIssues }
func (c *CreateIssues) Target() access.Target { return c.target(KindProject, c.ProjectID) }

// CreatedIssue is one item's result.
type CreatedIssue struct {
	Index    int    `json:"index"`
	ClientID string `json:"clientId,omitempty"`
	Issue
	Warnings []string `json:"warnings,omitempty"`
}

// IssuesCreated is issues.CreateIssues' result, in item order.
type IssuesCreated struct {
	Issues []CreatedIssue `json:"issues"`
}

type bulkResult struct{ created []CreatedIssue }

func (r bulkResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	p := port(tx)
	for k := range r.created {
		i, err := liveIssue(ctx, p, r.created[k].ID)
		if err != nil {
			return nil, err
		}
		r.created[k].Issue = i
	}
	return IssuesCreated{Issues: r.created}, nil
}

// itemRefusal reports whether err refuses one item (its input or a rule),
// rather than failing the whole write.
func itemRefusal(err error) (*pipeline.Error, bool) {
	var e *pipeline.Error
	if !errors.As(err, &e) {
		return nil, false
	}
	switch e.Code {
	case pipeline.CodeValidation, pipeline.CodeConflict, pipeline.CodeTooLarge, pipeline.CodeForbidden,
		pipeline.CodeNotFound, pipeline.CodeNonAI, pipeline.CodeLocked:
		return e, true
	}
	return nil, false
}

func createIssues(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *CreateIssues) (any, error) {
	if err := shared.CheckID("projectId", c.ProjectID); err != nil {
		return nil, err
	}
	if err := checkBatch(c.Issues); err != nil {
		return nil, err
	}
	if _, err := liveProject(ctx, port(tx), c.ProjectID); err != nil {
		return nil, err
	}
	if err := checkMarkdownWork(c.Issues); err != nil {
		return nil, err
	}
	var created []CreatedIssue
	var refused []map[string]any
	var first *pipeline.Error
	// Every item is tried, so one answer names all that is wrong; any refusal
	// then rolls the whole write back.
	for i, it := range c.Issues {
		one, err := c.create(ctx, tx, i, it)
		if err != nil {
			e, ok := itemRefusal(err)
			if !ok {
				return nil, err
			}
			if first == nil {
				first = e
			}
			refused = append(refused, refusedItem(i, it, e))
			continue
		}
		created = append(created, one)
		c.changed(KindIssue, one.ID)
	}
	if first != nil {
		return nil, pipeline.Errorf(first.Code, "%d of %d issues were refused, so none was created", len(refused), len(c.Issues)).
			WithDetails(map[string]any{"reason": "items", "items": refused})
	}
	c.changed(KindProject, c.ProjectID)
	return bulkResult{created}, nil
}

// checkBatch refuses an empty batch, one with too many items or too much
// Markdown, and client ids that are too long or shared by two items.
func checkBatch(items []NewIssue) error {
	switch n := len(items); {
	case n == 0:
		return shared.Invalid("issues_empty", "give at least one issue")
	case n > MaxBatch:
		return pipeline.Errorf(pipeline.CodeTooLarge, "%d issues are over the limit of %d", n, MaxBatch).
			WithDetails(map[string]any{"reason": "batch", "limit": MaxBatch})
	}
	// A larger batch would not be parsed before the write transaction.
	if markdownBytes(items) > doc.MaxBulkPreparedBytes {
		return pipeline.Errorf(pipeline.CodeTooLarge,
			"the descriptions are over %d bytes of Markdown together; split the batch", doc.MaxBulkPreparedBytes).
			WithDetails(map[string]any{"reason": "batch_markdown", "limit": doc.MaxBulkPreparedBytes})
	}
	seen := map[string]int{}
	for i, it := range items {
		if it.ClientID == "" {
			continue
		}
		if utf8.RuneCountInString(it.ClientID) > MaxClientIDLen {
			return shared.Invalid("client_id", "clientId of item %d is over %d characters", i, MaxClientIDLen)
		}
		if first, dup := seen[it.ClientID]; dup {
			return shared.Invalid("client_id", "items %d and %d have the same clientId", first, i)
		}
		seen[it.ClientID] = i
	}
	return nil
}

// markdownBytes is the size of a batch's descriptions together.
func markdownBytes(items []NewIssue) int {
	total := 0
	for _, item := range items {
		if item.Markdown != nil {
			total += len(*item.Markdown)
		}
	}
	return total
}

// checkMarkdownWork refuses a batch whose Markdown takes too long to convert
// as a whole.
func checkMarkdownWork(items []NewIssue) error {
	var work int64
	for _, item := range items {
		if item.Markdown == nil {
			continue
		}
		cost, err := doc.MarkdownWork(*item.Markdown)
		if err != nil {
			continue // Creating the item reports what is wrong with it.
		}
		work += cost
		if work > doc.MaxMarkdownWork {
			return pipeline.Errorf(pipeline.CodeTooLarge, "batch markdown exceeds the conversion complexity limit").
				WithDetails(map[string]any{"reason": "markdown_complexity"})
		}
	}
	return nil
}

// create runs issues.CreateIssue for the item at index.
func (c *CreateIssues) create(ctx context.Context, tx pipeline.Tx, index int, it NewIssue) (CreatedIssue, error) {
	id := derivedID(pipeline.CommandID(ctx), "issue/"+strconv.Itoa(index))
	raw, err := pipeline.Sub(ctx, tx, CmdCreateIssue, CreateIssue{
		orgCmd: orgCmd{OrgID: c.OrgID}, IssueID: id, ProjectID: c.ProjectID, Title: it.Title,
		Status: it.Status, Type: it.Type, Priority: it.Priority, Markdown: it.Markdown, Parent: it.Parent,
	})
	if err != nil {
		return CreatedIssue{}, err
	}
	var written IssueWritten
	if err := json.Unmarshal(raw, &written); err != nil {
		return CreatedIssue{}, err
	}
	return CreatedIssue{Index: index, ClientID: it.ClientID, Issue: Issue{ID: id}, Warnings: written.Warnings}, nil
}

// refusedItem describes a refused item in the error's details.
func refusedItem(index int, it NewIssue, e *pipeline.Error) map[string]any {
	item := map[string]any{"index": index, "code": e.Code, "message": e.Message}
	if it.ClientID != "" {
		item["clientId"] = it.ClientID
	}
	if len(e.Details) > 0 {
		item["details"] = e.Details
	}
	return item
}
