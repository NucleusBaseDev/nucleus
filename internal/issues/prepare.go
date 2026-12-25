package issues

import (
	"context"
	"slices"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

func (c *CreateIssue) NeedsPreparation() bool { return c.Markdown != nil }
func (c *CreateIssue) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}

func (c *UpdateDescriptionSection) NeedsPreparation() bool {
	return strings.TrimSpace(c.Markdown) != ""
}
func (c *UpdateDescriptionSection) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, c.Markdown)
}

func (c *UpdateDescription) NeedsPreparation() bool { return c.Markdown != nil }
func (c *UpdateDescription) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}

func (*UpdateDescription) AcquirePreparation(ctx context.Context) (func(), error) {
	return doc.AcquirePreparation(ctx)
}

func (c *UpdateDescription) PrepareWithSnapshot(ctx context.Context, old []byte, captured bool) (context.Context, error) {
	return doc.PrepareMarkdownWithOld(ctx, *c.Markdown, old, captured)
}

// NeedsPreparation only inspects at most MaxBatch string lengths; it never
// scans Markdown contents before capacity is acquired.
func (c *CreateIssues) NeedsPreparation() bool {
	if len(c.Issues) == 0 || len(c.Issues) > MaxBatch {
		return false
	}
	// The handler refuses a batch over the byte limit, unparsed.
	if markdownBytes(c.Issues) > doc.MaxBulkPreparedBytes {
		return false
	}
	return slices.ContainsFunc(c.Issues, func(i NewIssue) bool { return i.Markdown != nil })
}

func (c *CreateIssues) Prepare(ctx context.Context) (context.Context, func(), error) {
	inputs := make([]string, 0, len(c.Issues))
	for _, item := range c.Issues {
		if item.Markdown != nil {
			inputs = append(inputs, *item.Markdown)
		}
	}
	return doc.PrepareMarkdownBatch(ctx, inputs)
}
