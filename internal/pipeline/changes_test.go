package pipeline

import (
	"strings"
	"testing"
)

func TestLongValuesAreCut(t *testing.T) {
	var f FieldChanges
	fits := TextValue(strings.Repeat("é", MaxValueLen))
	f.RecordChange("title", TextValue(strings.Repeat("é", MaxValueLen+1)), fits)
	got := f.RecordedChanges()[0]
	if got.From.Text != fits.Text || !got.From.Cut || *got.To != *fits {
		t.Fatalf("change = %+v > %+v", got.From, got.To)
	}
}
