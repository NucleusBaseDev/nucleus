package issues

import (
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

func TestBulkPreparationByteAdmission(t *testing.T) {
	first := strings.Repeat("a", doc.MaxMarkdownBytes)
	second := strings.Repeat("b", doc.MaxMarkdownBytes)
	small := "x"
	eligible := &CreateIssues{Issues: []NewIssue{{Markdown: &first}, {Markdown: &second}}}
	if !eligible.NeedsPreparation() {
		t.Fatal("exactly 8 MiB should be eligible")
	}
	eligible.Issues = append(eligible.Issues, NewIssue{Markdown: &small})
	if eligible.NeedsPreparation() {
		t.Fatal("over 8 MiB should use existing path")
	}
	tooMany := &CreateIssues{Issues: make([]NewIssue, MaxBatch+1)}
	tooMany.Issues[0].Markdown = &small
	if tooMany.NeedsPreparation() {
		t.Fatal("invalid item count should use existing path")
	}
}
