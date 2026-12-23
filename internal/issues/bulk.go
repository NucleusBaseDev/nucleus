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
	switch n := len(c.Issues); {
	case n == 0:
		return nil, shared.Invalid("issues_empty", "give at least one issue")
	case n > MaxBatch:
		return nil, pipeline.Errorf(pipeline.CodeTooLarge, "%d issues are over the limit of %d", n, MaxBatch).
			WithDetails(map[string]any{"reason": "batch", "limit": MaxBatch})
	}
	seen := map[string]int{}
	for i, it := range c.Issues {
		if it.ClientID == "" {
			continue
		}
		if utf8.RuneCountInString(it.ClientID) > MaxClientIDLen {
			return nil, shared.Invalid("client_id", "clientId of item %d is over %d characters", i, MaxClientIDLen)
		}
		if first, dup := seen[it.ClientID]; dup {
			return nil, shared.Invalid("client_id", "items %d and %d have the same clientId", first, i)
		}
		seen[it.ClientID] = i
	}
	if _, err := liveProject(ctx, port(tx), c.ProjectID); err != nil {
		return nil, err
	}
	var work int64
	for _, item := range c.Issues {
		if item.Markdown == nil {
			continue
		}
		cost, err := doc.MarkdownWork(*item.Markdown)
		if err != nil {
			continue
		} // The item validation below reports individual refusals.
		work += cost
		if work > doc.MaxMarkdownWork {
			return nil, pipeline.Errorf(pipeline.CodeTooLarge, "batch markdown exceeds the conversion complexity limit").WithDetails(map[string]any{"reason": "markdown_complexity"})
		}
	}
	command := pipeline.CommandID(ctx)
	var created []CreatedIssue
	var refused []map[string]any
	var first *pipeline.Error
	// Every item is tried, so one answer names all that is wrong; any refusal
	// then rolls the whole write back.
	for i, it := range c.Issues {
		id := derivedID(command, "issue/"+strconv.Itoa(i))
		raw, err := pipeline.Sub(ctx, tx, CmdCreateIssue, CreateIssue{
			orgCmd: orgCmd{OrgID: c.OrgID}, IssueID: id, ProjectID: c.ProjectID, Title: it.Title,
			Status: it.Status, Type: it.Type, Priority: it.Priority, Markdown: it.Markdown, Parent: it.Parent,
		})
		if err != nil {
			e, ok := itemRefusal(err)
			if !ok {
				return nil, err
			}
			if first == nil {
				first = e
			}
			item := map[string]any{"index": i, "code": e.Code, "message": e.Message}
			if it.ClientID != "" {
				item["clientId"] = it.ClientID
			}
			if len(e.Details) > 0 {
				item["details"] = e.Details
			}
			refused = append(refused, item)
			continue
		}
		var written IssueWritten
		if err := json.Unmarshal(raw, &written); err != nil {
			return nil, err
		}
		created = append(created, CreatedIssue{Index: i, ClientID: it.ClientID, Issue: Issue{ID: id}, Warnings: written.Warnings})
		c.changed(KindIssue, id)
	}
	if first != nil {
		return nil, pipeline.Errorf(first.Code, "%d of %d issues were refused, so none was created", len(refused), len(c.Issues)).
			WithDetails(map[string]any{"reason": "items", "items": refused})
	}
	c.changed(KindProject, c.ProjectID)
	return bulkResult{created}, nil
}
