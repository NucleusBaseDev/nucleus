package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

func (c *CreatePage) NeedsPreparation() bool { return c.Markdown != nil }
func (c *CreatePage) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}

func (c *UpdatePageContent) NeedsPreparation() bool { return c.Markdown != nil }
func (c *UpdatePageContent) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}
