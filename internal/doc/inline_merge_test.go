package doc

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func alternatingMarkedWhitespace(n int) *Doc {
	nodes := make([]*Node, 0, 2*n+1)
	for range n {
		nodes = append(nodes,
			&Node{Type: TypeText, Text: "a"},
			&Node{Type: TypeText, Text: " ", Marks: []Mark{{Type: MarkBold}}},
		)
	}
	nodes = append(nodes, &Node{Type: TypeText, Text: "z"})
	return &Doc{SchemaVersion: SchemaVersion, Content: []*Node{{
		Type: TypeParagraph, Attrs: map[string]any{"id": "01900000-0000-7000-8000-000000000000"}, Content: nodes,
	}}}
}

func TestValidateManyMarkedSpaces(t *testing.T) {
	const pairs = 16000
	d := alternatingMarkedWhitespace(pairs)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := Validate(d); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	// The previous repeated concatenation allocated over 500 MiB for this
	// fixture. Leave ample headroom for runtime and dependency variation.
	if used := after.TotalAlloc - before.TotalAlloc; used > 128<<20 {
		t.Fatalf("validation allocated %d bytes for %d pairs", used, pairs)
	}
	got := d.Content[0].Content
	if len(got) != 1 || got[0].Text != strings.Repeat("a ", pairs)+"z" || len(got[0].Marks) != 0 {
		t.Fatalf("unexpected canonical inline content: %d nodes", len(got))
	}
}

func TestPrepareInlineKeepsMarkBoundariesAndInput(t *testing.T) {
	bold := []Mark{{Type: MarkBold}}
	in := []*Node{
		{Type: TypeHardBreak},
		{Type: TypeText, Text: "one"},
		{Type: TypeText, Text: " ", Marks: bold},
		{Type: TypeText, Text: "two"},
		{Type: TypeText, Text: " bold", Marks: bold},
		{Type: TypeText, Text: "!", Marks: bold},
		{Type: TypeHardBreak},
		{Type: TypeText, Text: "next"},
		{Type: TypeText, Text: " part"},
		{Type: TypeHardBreak},
	}
	out := prepareInline(in)
	if len(out) != 4 || out[0].Text != "one two" || len(out[0].Marks) != 0 || out[1].Text != " bold!" || !marksEqual(out[1].Marks, bold) || out[2].Type != TypeHardBreak || out[3].Text != "next part" {
		t.Fatalf("unexpected merged content: %#v", out)
	}
	if in[1].Text != "one" || in[2].Text != " " || !marksEqual(in[2].Marks, bold) {
		t.Fatal("render preparation mutated input")
	}
}

func BenchmarkValidateMarkedSpaces(b *testing.B) {
	for _, n := range []int{1000, 4000, 16000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				d := alternatingMarkedWhitespace(n)
				b.StartTimer()
				if err := Validate(d); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
