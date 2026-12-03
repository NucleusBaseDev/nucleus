package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

func (c *CreateIssue) NeedsPreparation() bool { return c.Markdown != nil }
func (c *CreateIssue) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}

func (c *UpdateDescription) NeedsPreparation() bool { return c.Markdown != nil }
func (c *UpdateDescription) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}
