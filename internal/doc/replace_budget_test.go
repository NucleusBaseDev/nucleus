package doc

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestIndependentHeadingsAndUnchangedNestedLargeDocument(t *testing.T) {
	if err := CheckMarkdown(strings.Repeat("# **heading**\n", 4000)); err != nil {
		t.Fatalf("independent headings: %v", err)
	}
	for _, line := range []string{"- **item**\n", "1. **item**\n", "> - **item**\n", "**paragraph**\n\n"} {
		if err := CheckMarkdown(strings.Repeat(line, 4000)); err != nil {
			t.Fatalf("independent %q blocks: %v", line, err)
		}
	}
	md := strings.Repeat("> ", 6) + strings.Repeat("word ", 300000) + "\n"
	old, err := Convert(nil, md, nil)
	if err != nil {
		t.Fatal(err)
	}
	before, err := MarshalJSON(old)
	if err != nil {
		t.Fatal(err)
	}
	next, err := Convert(old, md, nil)
	if err != nil {
		t.Fatalf("unchanged nested document: %v", err)
	}
	after, err := MarshalJSON(next)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("unchanged document lost IDs or content")
	}
}

// overlapFixture is below the existing byte, depth and Markdown-work limits,
// but makes every old/new block pair share many words without being identical.
func overlapFixture(blocks, uniqueWords int) (string, string) {
	var common, old, next strings.Builder
	for i := range uniqueWords {
		fmt.Fprintf(&common, "w%d ", i)
	}
	for i := range blocks {
		fmt.Fprintf(&old, "%sold%d\n\n", common.String(), i)
		fmt.Fprintf(&next, "%snew%d\n\n", common.String(), i)
	}
	fmt.Fprintf(&next, "%sinserted\n\n", common.String())
	return old.String(), next.String()
}

func TestIDMatchingBudgetRefusesWithoutMutatingOldTree(t *testing.T) {
	oldMarkdown, nextMarkdown := overlapFixture(650, 256)
	if err := CheckMarkdown(nextMarkdown); err != nil {
		t.Fatalf("fixture exceeds Markdown limits: %v", err)
	}
	old, err := FromMarkdown(oldMarkdown, nil)
	if err != nil {
		t.Fatal(err)
	}
	before, err := MarshalJSON(old)
	if err != nil || len(before) > 2<<20 {
		t.Fatalf("old tree: %d bytes, %v", len(before), err)
	}
	if _, err = Convert(old, nextMarkdown, nil); !errors.Is(err, ErrIDMatchTooComplex) {
		t.Fatalf("hostile replacement: %v", err)
	}
	after, err := MarshalJSON(old)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("refusal changed the original tree")
	}
	// The same large document still round-trips and keeps every block ID.
	unchanged, err := Convert(old, oldMarkdown, nil)
	if err != nil {
		t.Fatalf("unchanged replacement: %v", err)
	}
	stable, err := MarshalJSON(unchanged)
	if err != nil || !bytes.Equal(before, stable) {
		t.Fatal("unchanged document lost IDs or content")
	}
}

func TestIDMatchingBudgetIsSharedAcrossNestedGroups(t *testing.T) {
	makeGroup := func(prefix string, n int) *Node {
		var children []*Node
		for i := range n {
			children = append(children, block(TypeParagraph, nil, &Node{Type: TypeText, Text: fmt.Sprintf("shared words %s%d", prefix, i)}))
		}
		return block(TypeBlockquote, nil, children...)
	}
	old := &Doc{SchemaVersion: SchemaVersion, Content: []*Node{makeGroup("oldA", 30), makeGroup("oldB", 30)}}
	next := &Doc{SchemaVersion: SchemaVersion, Content: []*Node{makeGroup("newA", 31), makeGroup("newB", 31)}}
	AssignIDs(old)
	AssignIDs(next)
	one := newIDMatcher()
	if err := one.matchIDs(old.Content[:1], next.Content[:1]); err != nil {
		t.Fatal(err)
	}
	spent := MaxIDMatchWork - one.remaining
	two := &idMatcher{remaining: spent + 100, remainingCells: MaxIDMatchCells}
	if err := two.matchIDs(old.Content, next.Content); !errors.Is(err, ErrIDMatchTooComplex) {
		t.Fatalf("nested work should share one budget: spent %d, error %v", spent, err)
	}
	usedCells := MaxIDMatchCells - one.remainingCells
	cells := &idMatcher{remaining: MaxIDMatchWork, remainingCells: usedCells + 1}
	if err := cells.matchIDs(old.Content, next.Content); !errors.Is(err, ErrIDMatchTooComplex) {
		t.Fatalf("nested tables should share one cell budget: spent %d, error %v", usedCells, err)
	}
}

func TestIDMatchingUnderBudgetPreservesFuzzyAlignment(t *testing.T) {
	oldMarkdown, nextMarkdown := overlapFixture(200, 48)
	old, err := FromMarkdown(oldMarkdown, nil)
	if err != nil {
		t.Fatal(err)
	}
	next, err := Convert(old, nextMarkdown, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range old.Content {
		if oldID, newID := attrString(old.Content[i], "id"), attrString(next.Content[i], "id"); oldID != newID {
			t.Fatalf("block %d lost its ID: %s != %s", i, oldID, newID)
		}
	}
	if got := attrString(next.Content[len(next.Content)-1], "id"); got == "" || got == attrString(old.Content[len(old.Content)-1], "id") {
		t.Fatal("inserted block did not receive its own ID")
	}
}

func BenchmarkIDMatchingBudgetRejectsHostileOverlap(b *testing.B) {
	oldMarkdown, nextMarkdown := overlapFixture(1500, 256)
	old, err := FromMarkdown(oldMarkdown, nil)
	if err != nil {
		b.Fatal(err)
	}
	next, err := FromMarkdown(nextMarkdown, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		matcher := newIDMatcher()
		if err := matcher.matchIDs(old.Content, next.Content); !errors.Is(err, ErrIDMatchTooComplex) {
			b.Fatal(err)
		}
	}
}

func BenchmarkIDMatchingBudgetFullWrite(b *testing.B) {
	oldMarkdown, nextMarkdown := overlapFixture(1500, 256)
	old, err := FromMarkdown(oldMarkdown, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(old, nextMarkdown, nil); !errors.Is(err, ErrIDMatchTooComplex) {
			b.Fatal(err)
		}
	}
}
