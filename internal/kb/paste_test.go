package kb_test

import (
	"errors"
	"strings"
	"testing"

	ndoc "github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestPasteMarkdown(t *testing.T) {
	md := "# T\n\n- a\n- b\n\n```go\nx\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n[x](https://e.com) and ENG-7 [s](nucleus://page/Docs/Setup)\n"
	raw, err := kb.PasteMarkdown(md)
	if err != nil {
		t.Fatal(err)
	}
	d, err := ndoc.ParseJSON(raw)
	if err != nil {
		t.Fatalf("not a valid tree: %v", err)
	}
	var types []string
	for _, n := range d.Content {
		types = append(types, n.Type)
	}
	if got := strings.Join(types, ","); got != "heading,bulletList,codeBlock,table,paragraph" {
		t.Fatalf("blocks = %s", got)
	}
	// Every block has an id, and two pastes never share one.
	again, _ := kb.PasteMarkdown(md)
	d2, _ := ndoc.ParseJSON(again)
	for i, n := range d.Content {
		id, _ := n.Attrs["id"].(string)
		if id == "" || id == d2.Content[i].Attrs["id"] {
			t.Fatalf("block %d id %q is missing or reused", i, id)
		}
	}
	// Nothing is resolved: the key stays text, the page path a plain link.
	if out := ndoc.ToMarkdown(d); !strings.Contains(out, "ENG-7") || strings.Contains(out, "nucleus://issue") {
		t.Fatalf("resolved something: %s", out)
	}

	_, err = kb.PasteMarkdown(strings.Repeat("a", ndoc.MaxMarkdownBytes+1))
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != pipeline.CodeTooLarge {
		t.Fatalf("too large: %v", err)
	}
	_, err = kb.PasteMarkdown(":::html\n" + strings.Repeat("a", ndoc.MaxHTMLBlockBytes+1) + "\n:::")
	if !errors.As(err, &pe) || pe.Details["reason"] != "html_block" {
		t.Fatalf("HTML block too large: %v", err)
	}
	if raw, err = kb.PasteMarkdown(":::html\n<p>a</p>\n:::"); err != nil || !strings.Contains(string(raw), `"htmlBlock"`) {
		t.Fatalf("HTML block = %s, %v", raw, err)
	}
}
