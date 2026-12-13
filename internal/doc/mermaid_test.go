package doc

import (
	"strings"
	"testing"
)

// Mermaid (AD-9, BEN-55) is a round-trippable fenced `mermaid` code block:
// the source is kept byte for byte, and canonical output always uses a
// backtick fence, longer than any backtick run inside.
func TestMermaidSourceExact(t *testing.T) {
	source := "%% note\nflowchart TD\n  A[\"q \\\"x\\\"\"] -->> B   \n\n\n  B --> C\n  C --> D[```]"
	for _, md := range []string{
		"````mermaid\n" + source + "\n````\n",
		"~~~~mermaid\n" + source + "\n~~~~\n",
	} {
		d, err := FromMarkdown(md, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Content) != 1 || d.Content[0].Type != TypeCodeBlock || attrString(d.Content[0], "language") != "mermaid" {
			t.Fatalf("%q: not one mermaid code block: %+v", md, d.Content)
		}
		if got := d.Content[0].Content[0].Text; got != source {
			t.Fatalf("%q: source changed\n--- got\n%q\n--- want\n%q", md, got, source)
		}
		out := ToMarkdown(d)
		if want := "````mermaid\n" + source + "\n````\n"; out != want {
			t.Fatalf("%q: ToMarkdown\n--- got\n%s\n--- want\n%s", md, out, want)
		}
		back, err := FromMarkdown(out, nil)
		if err != nil || ToMarkdown(back) != out {
			t.Fatalf("not a fixed point: %v", err)
		}
	}
	d, err := FromMarkdown("~~~mermaid\ngraph LR\n  A --> B\n~~~\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out := ToMarkdown(d); !strings.HasPrefix(out, "```mermaid\n") {
		t.Fatalf("a tilde fence is written back as %q", out)
	}
}
