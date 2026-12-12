package doc

import (
	"reflect"
	"testing"
)

func TestBlockTexts(t *testing.T) {
	d, err := FromMarkdown("# Launch plan\n\nShip **the**  beta\\\nsoon.\n\n- first\n  - nested\n\n```\ncode here\n```\n\n| a | b |\n| --- | --- |\n| c | d |\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	ids := map[string]bool{}
	for _, b := range BlockTexts(d) {
		got = append(got, b.Text)
		if b.BlockID == "" || ids[b.BlockID] {
			t.Fatalf("block id %q missing or repeated", b.BlockID)
		}
		ids[b.BlockID] = true
	}
	want := []string{"Launch plan", "Ship the beta soon.", "first", "nested", "code here", "a", "b", "c", "d"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("texts = %q, want %q", got, want)
	}
}
