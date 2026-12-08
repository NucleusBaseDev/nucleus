package kb

import (
	"context"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

func (c *CreatePage) NeedsPreparation() bool { return c.Markdown != nil }
func (c *CreatePage) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}

func (c *UpdatePageSection) NeedsPreparation() bool { return strings.TrimSpace(c.Markdown) != "" }
func (c *UpdatePageSection) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, c.Markdown)
}

func (c *UpdatePageContent) NeedsPreparation() bool { return c.Markdown != nil }
func (c *UpdatePageContent) Prepare(ctx context.Context) (context.Context, func(), error) {
	return doc.PrepareMarkdown(ctx, *c.Markdown)
}

func (*UpdatePageContent) AcquirePreparation(ctx context.Context) (func(), error) {
	return doc.AcquirePreparation(ctx)
}

func (c *UpdatePageContent) PrepareWithSnapshot(ctx context.Context, old []byte, captured bool) (context.Context, error) {
	return doc.PrepareMarkdownWithOld(ctx, *c.Markdown, old, captured)
}
