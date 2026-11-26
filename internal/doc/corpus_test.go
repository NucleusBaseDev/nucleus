package doc

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The golden corpus lives at <module>/testdata/corpus:
//
//	<case>.json + <case>.md          canonical pairs, checked both ways
//	agent/<case>.md + <case>.json    non-canonical input and the tree it means
//	idpreserve/<case>/old.json, new.md, want.json
//	                                 Replace cases; an id of "new" in want.json
//	                                 means a fresh id
//	invalid/<case>.json + <case>.err trees ParseJSON rejects; .err is a
//	                                 substring of the validation error
//
// Corpus trees may omit block ids (except old.json); they are assigned
// before validation. Set DOC_CORPUS_UPDATE=1 to rewrite the .json of
// canonical and agent cases from the parser, then review the diff.
const corpusDir = "../../testdata/corpus"

var update = os.Getenv("DOC_CORPUS_UPDATE") == "1"

const (
	testIssueID = "019a0000-0000-7000-8000-000000000007"
	testPageID  = "019a0000-0000-7000-8000-0000000000a1"
)

type testResolver struct{}

func (testResolver) ResolveIssue(key string) (string, bool) {
	if key == "ENG-7" {
		return testIssueID, true
	}
	return "", false
}

func (testResolver) ResolvePage(path string) (string, bool) {
	if path == "Docs/Setup Guide" {
		return testPageID, true
	}
	return "", false
}

// loadTree reads a corpus tree, assigning missing ids.
func loadTree(t *testing.T, path string) *Doc {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d Doc
	if err := dec.Decode(&d); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	AssignIDs(&d)
	if err := Validate(&d); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return &d
}

// stripped is the tree's JSON without block ids.
func stripped(t *testing.T, d *Doc) string {
	t.Helper()
	data, err := MarshalJSON(d)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	var strip func(any)
	strip = func(x any) {
		switch x := x.(type) {
		case map[string]any:
			if a, ok := x["attrs"].(map[string]any); ok {
				delete(a, "id")
				if len(a) == 0 {
					delete(x, "attrs")
				}
			}
			for _, c := range x {
				strip(c)
			}
		case []any:
			for _, c := range x {
				strip(c)
			}
		}
	}
	strip(v)
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func writeStripped(t *testing.T, path string, d *Doc) {
	t.Helper()
	if err := os.WriteFile(path, []byte(stripped(t, d)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func cases(t *testing.T, dir, ext string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, "*"+ext))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range m {
		out = append(out, strings.TrimSuffix(p, ext))
	}
	sort.Strings(out)
	return out
}

func fromMD(t *testing.T, md string) *Doc {
	t.Helper()
	d, err := FromMarkdown(md, testResolver{})
	if err != nil {
		t.Fatalf("FromMarkdown: %v", err)
	}
	return d
}

func TestCorpusRoundTrip(t *testing.T) {
	cs := cases(t, corpusDir, ".md")
	if len(cs) == 0 {
		t.Fatal("no corpus cases")
	}
	for _, c := range cs {
		t.Run(filepath.Base(c), func(t *testing.T) {
			md := readFile(t, c+".md")
			if update {
				writeStripped(t, c+".json", fromMD(t, md))
			}
			tree := loadTree(t, c+".json")
			if got := ToMarkdown(tree); got != md {
				t.Errorf("ToMarkdown mismatch\n--- got\n%s\n--- want\n%s", got, md)
			}
			back := fromMD(t, md)
			if got, want := stripped(t, back), stripped(t, tree); got != want {
				t.Errorf("FromMarkdown mismatch\n--- got\n%s\n--- want\n%s", got, want)
			}
			if again := ToMarkdown(back); again != md {
				t.Errorf("not a fixed point\n--- got\n%s\n--- want\n%s", again, md)
			}
		})
	}
}

func TestCorpusAgentMarkdown(t *testing.T) {
	dir := filepath.Join(corpusDir, "agent")
	cs := cases(t, dir, ".md")
	if len(cs) == 0 {
		t.Fatal("no agent cases")
	}
	for _, c := range cs {
		t.Run(filepath.Base(c), func(t *testing.T) {
			got := fromMD(t, readFile(t, c+".md"))
			if update {
				writeStripped(t, c+".json", got)
			}
			want := loadTree(t, c+".json")
			if g, w := stripped(t, got), stripped(t, want); g != w {
				t.Errorf("tree mismatch\n--- got\n%s\n--- want\n%s", g, w)
			}
			out := ToMarkdown(got)
			if again := ToMarkdown(fromMD(t, out)); again != out {
				t.Errorf("canonical output is not a fixed point\n--- first\n%s\n--- second\n%s", out, again)
			}
		})
	}
}

func blockIDs(nodes []*Node, out *[]string) {
	walkBlocks(nodes, func(n *Node) { *out = append(*out, attrString(n, "id")) })
}

func TestCorpusIDPreservation(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(corpusDir, "idpreserve", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no idpreserve cases (%v)", err)
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			old, err := ParseJSON([]byte(readFile(t, filepath.Join(dir, "old.json"))))
			if err != nil {
				t.Fatalf("old.json: %v", err)
			}
			got, err := Replace(old, readFile(t, filepath.Join(dir, "new.md")), testResolver{})
			if err != nil {
				t.Fatal(err)
			}
			wantRaw := readFile(t, filepath.Join(dir, "want.json"))
			var want Doc
			dec := json.NewDecoder(strings.NewReader(wantRaw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&want); err != nil {
				t.Fatal(err)
			}
			var wantIDs, gotIDs, oldIDs []string
			blockIDs(want.Content, &wantIDs)
			blockIDs(got.Content, &gotIDs)
			blockIDs(old.Content, &oldIDs)
			// Compare shapes with ids removed, then ids position by position.
			walkBlocks(want.Content, func(n *Node) { delete(n.Attrs, "id") })
			AssignIDs(&want)
			if err := Validate(&want); err != nil {
				t.Fatalf("want.json: %v", err)
			}
			if g, w := stripped(t, got), stripped(t, &want); g != w {
				t.Fatalf("tree mismatch\n--- got\n%s\n--- want\n%s", g, w)
			}
			isOld := map[string]bool{}
			for _, id := range oldIDs {
				isOld[id] = true
			}
			for i, w := range wantIDs {
				g := gotIDs[i]
				switch {
				case w == "new" && isOld[g]:
					t.Errorf("block %d: want a new id, got old id %s", i, g)
				case w != "new" && g != w:
					t.Errorf("block %d: want id %s, got %s", i, w, g)
				}
			}
		})
	}
}

func TestCorpusInvalid(t *testing.T) {
	dir := filepath.Join(corpusDir, "invalid")
	cs := cases(t, dir, ".json")
	if len(cs) == 0 {
		t.Fatal("no invalid cases")
	}
	for _, c := range cs {
		t.Run(filepath.Base(c), func(t *testing.T) {
			_, err := ParseJSON([]byte(readFile(t, c+".json")))
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("want *ValidationError, got %v", err)
			}
			if ve.Code() != "validation" {
				t.Errorf("code %q", ve.Code())
			}
			if want := strings.TrimSpace(readFile(t, c+".err")); !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not contain %q", err, want)
			}
		})
	}
}

// usedTypes collects every node and mark type in a JSON tree.
func usedTypes(t *testing.T, path string, used map[string]bool) {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(readFile(t, path)), &v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var walk func(any)
	walk = func(x any) {
		switch x := x.(type) {
		case map[string]any:
			if s, ok := x["type"].(string); ok {
				used[s] = true
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	walk(v)
}

// coverageGaps names registered types that have no projection or no
// round-trip corpus case.
func coverageGaps(types []Spec, used map[string]bool) []string {
	var out []string
	for _, s := range types {
		if s.Projection == ProjectionNone {
			out = append(out, s.Name+": registered with no Markdown projection")
		}
		if !used[s.Name] {
			out = append(out, s.Name+": no corpus case")
		}
	}
	return out
}

func corpusUsed(t *testing.T) map[string]bool {
	used := map[string]bool{}
	for _, c := range cases(t, corpusDir, ".json") {
		usedTypes(t, c+".json", used)
	}
	return used
}

func TestCorpusCoversRegistry(t *testing.T) {
	for _, gap := range coverageGaps(Types(), corpusUsed(t)) {
		t.Error(gap)
	}
}

func TestCoverageGapsNameNewType(t *testing.T) {
	types := append(Types(), Spec{Name: "futureBlock", Kind: KindBlock, Projection: RoundTrip},
		Spec{Name: "noProjection", Kind: KindBlock})
	got := strings.Join(coverageGaps(types, corpusUsed(t)), "\n")
	for _, want := range []string{"futureBlock: no corpus case", "noProjection: registered with no Markdown projection"} {
		if !strings.Contains(got, want) {
			t.Errorf("gaps %q missing %q", got, want)
		}
	}
}
