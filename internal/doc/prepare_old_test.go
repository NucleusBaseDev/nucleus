package doc

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPreparedOldRequiresExactBytes(t *testing.T) {
	old := []byte(`{"schemaVersion":1,"content":[{"type":"paragraph","attrs":{"id":"01900000-0000-7000-8000-000000000000"},"content":[{"type":"text","text":"old"}]}]}`)
	other := bytes.Replace(old, []byte(`"old"`), []byte(`"new"`), 1)
	release, err := AcquirePreparation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, err := PrepareMarkdownWithOld(context.Background(), "new", old, true)
	if err != nil {
		t.Fatal(err)
	}
	prepared := ctx.Value(preparedOldKey{}).(*preparedOld)
	same, err := ParsePreparedOld(ctx, old)
	if err != nil || same != prepared.tree {
		t.Fatalf("matching snapshot was not reused: %v", err)
	}
	changed, err := ParsePreparedOld(ctx, other)
	if err != nil || changed == same || changed.Content[0].Content[0].Text != "new" {
		t.Fatalf("different bytes reused old tree: %+v %v", changed, err)
	}
}

func TestPreparedOldPreservesCanonicalOutputIDsAndWarnings(t *testing.T) {
	old, err := FromMarkdown("# Heading\n\nSee [ENG-7] and **old**.\n\n<details><summary>Summary</summary>\n\nBody\n\n</details>\n", testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := MarshalJSON(old)
	if err != nil {
		t.Fatal(err)
	}
	md := "# Heading\n\nSee [ENG-7] and **new**.\n\n<details><summary>Summary</summary>\n\nBody\n\n</details>\n"
	want, wantWarnings, err := ConvertWithWarnings(old, md, testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	release, err := AcquirePreparation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, err := PrepareMarkdownWithOld(context.Background(), md, raw, true)
	if err != nil {
		t.Fatal(err)
	}
	preparedOld, err := ParsePreparedOld(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	got, gotWarnings, err := ConvertPreparedWithWarnings(ctx, preparedOld, md, testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) || !reflect.DeepEqual(wantWarnings, gotWarnings) {
		t.Fatalf("prepared old output differs: warnings %v/%v", wantWarnings, gotWarnings)
	}
}

func TestPreparedNoncanonicalOldTreeAndUnresolvedReferences(t *testing.T) {
	const blockID = "01900000-0000-7000-8000-000000000000"
	raw := []byte(`{"schemaVersion":1,"content":[{"type":"paragraph","attrs":{"id":"` + blockID + `"},"content":[{"type":"text","text":" old ","marks":[{"type":"bold"}]},{"type":"text","text":" text"}]}]}`)
	legacyOld, err := ParseJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := MarshalJSON(legacyOld)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(canonical, raw) {
		t.Fatal("old input must require canonicalization")
	}
	md := "See [not readable](nucleus://issue/NO-1) and **new**.\n\n:::attachment{id=" + NewID() + "}\n:::\n"
	want, warnings, err := ConvertWithWarnings(legacyOld, md, testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(warnings, "unknown_attachment_dropped") {
		t.Fatalf("missing dropped attachment warning: %v", warnings)
	}
	if !strings.Contains(ToMarkdown(want), "nucleus://issue/NO-1") {
		t.Fatal("unresolved reference was lost")
	}
	release, err := AcquirePreparation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, err := PrepareMarkdownWithOld(context.Background(), md, raw, true)
	if err != nil {
		t.Fatal(err)
	}
	preparedOld, err := ParsePreparedOld(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	got, gotWarnings, err := ConvertPreparedWithWarnings(ctx, preparedOld, md, testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotWarnings, warnings) {
		t.Fatalf("prepared conversion mismatch: warnings=%v want=%v", gotWarnings, warnings)
	}
	if got.Content[0].Attrs["id"] != blockID {
		t.Fatalf("old block id lost: %v", got.Content[0].Attrs["id"])
	}
}

func TestCheckJSONStructureMatchesParseErrors(t *testing.T) {
	for _, input := range []string{
		`not json`, `{}`, `{"schemaVersion":1,"content":[]} {}`,
		`{"schemaVersion":1,"content":[{"type":"paragraph","attrs":{"id":"bad"}}]}`,
		`{"schemaVersion":1,"content":[]}`,
	} {
		_, want := ParseJSON([]byte(input))
		got := CheckJSONStructure([]byte(input))
		if (want == nil) != (got == nil) || want != nil && want.Error() != got.Error() {
			t.Errorf("%s: structure %v, parse %v", input, got, want)
		}
	}
}

func TestPreparedOldCanceledAfterParsingReleasesPermit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	old := oldPreparationHook
	oldPreparationHook = cancel
	defer func() { oldPreparationHook = old }()
	release, err := AcquirePreparation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = PrepareMarkdownWithOld(ctx, "new", []byte(`{"schemaVersion":1,"content":[]}`), true)
	release()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	check, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	r1, err := AcquirePreparation(check)
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	r2, err := AcquirePreparation(check)
	if err != nil {
		t.Fatal(err)
	}
	r2()
}
