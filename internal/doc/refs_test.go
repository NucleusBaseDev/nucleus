package doc

import (
	"reflect"
	"testing"
)

func TestReferences(t *testing.T) {
	const (
		p1 = "01900000-0000-7000-8000-000000000001"
		p2 = "01900000-0000-7000-8000-000000000002"
		i1 = "01900000-0000-7000-8000-000000000003"
		h1 = "01900000-0000-7000-8000-000000000004"
	)
	d, err := FromMarkdown("See [a](nucleus://page/"+p1+") and [b](nucleus://page/"+p1+") and [ENG-1](nucleus://issue/"+i1+").\n\n"+
		"- item [s](nucleus://page/"+p2+"#"+h1+")\n\n| x |\n| --- |\n| [c](nucleus://page/"+p1+") |\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	refs := References(d)
	para := attrString(d.Content[0], "id")
	item := attrString(d.Content[1].Content[0].Content[0], "id")
	cell := attrString(d.Content[2].Content[1].Content[0], "id")
	want := []Ref{
		{BlockID: para, TargetKind: RefPage, TargetID: p1},
		{BlockID: para, TargetKind: RefIssue, TargetID: i1},
		{BlockID: item, TargetKind: RefPage, TargetID: p2, TargetBlockID: h1},
		{BlockID: cell, TargetKind: RefPage, TargetID: p1},
	}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("References =\n%+v\nwant\n%+v", refs, want)
	}
	for _, r := range refs {
		if !IsBlockID(r.BlockID) {
			t.Errorf("block id %q is not a block id", r.BlockID)
		}
	}
	if got := References(&Doc{SchemaVersion: SchemaVersion}); len(got) != 0 {
		t.Errorf("empty doc refs = %v", got)
	}
}
