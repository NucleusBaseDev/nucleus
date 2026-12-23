package kb

import (
	"encoding/json"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// PasteMarkdown is the tree of Markdown text pasted into an editor (FR-28,
// AD-8): internal/doc's canonical parser, so a paste reads exactly as an
// agent's write of the same Markdown would. It serves every editor (pages,
// issue descriptions and comments), which is why it reads nothing: no issue
// key, page path or file is resolved (a nil resolver), so such targets stay
// plain links or text. Every block has a fresh id; the editor gives pasted
// blocks new ids again as it inserts them. Errors are AD-18 codes:
// `too_large` over the Markdown limits, `validation` for Markdown no tree
// can hold.
func PasteMarkdown(md string) (json.RawMessage, error) {
	if err := doc.CheckMarkdown(md); err != nil {
		return nil, markdownError(err)
	}
	d, err := doc.FromMarkdown(md, nil)
	if err != nil {
		return nil, markdownError(err)
	}
	return shared.EncodeContent(d, MaxContentBytes)
}
