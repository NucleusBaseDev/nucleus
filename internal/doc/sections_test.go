package doc

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Golden section cases live at <corpus>/sections/<case>:
//
//	doc.md       the page
//	want.json    its section index, each section with the Markdown of its extent
//	refs.json    section references and what they resolve to
//
// DOC_CORPUS_UPDATE=1 rewrites want.json; review the diff.
func TestSectionCorpus(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(corpusDir, "sections", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no section cases: %v", err)
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			d := fromMD(t, readFile(t, filepath.Join(dir, "doc.md")))
			index := Sections(d)
			checkSectionIndex(t, d, index, filepath.Join(dir, "want.json"))
			checkSectionRefs(t, d, index, filepath.Join(dir, "refs.json"))
		})
	}
}

type goldenSection struct {
	Level    int    `json:"level"`
	Text     string `json:"text"`
	Path     string `json:"path"`
	Markdown string `json:"markdown"`
}

func checkSectionIndex(t *testing.T, d *Doc, index []Section, want string) {
	t.Helper()
	var got []goldenSection
	for _, s := range index {
		// By id: the exact section, whatever its text.
		found, blocks, err := ResolveSection(d, s.ID)
		if err != nil || found != s || len(blocks) == 0 || blocks[0].Attrs["id"] != s.ID {
			t.Fatalf("by id %s = %+v %v", s.Path, found, err)
		}
		// The blocks are the document's own, ids and all.
		for _, b := range blocks {
			if !IsBlockID(attrString(b, "id")) {
				t.Fatalf("%s: block without id", s.Path)
			}
		}
		got = append(got, goldenSection{s.Level, s.Text, s.Path, ToMarkdown(&Doc{SchemaVersion: SchemaVersion, Content: blocks})})
	}
	b, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if update {
		if err := os.WriteFile(want, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if g := string(b) + "\n"; g != readFile(t, want) {
		t.Errorf("index differs from %s:\n%s", want, g)
	}
}

type sectionRef struct {
	Ref       string   `json:"ref"`
	Want      string   `json:"want"`
	Missing   bool     `json:"missing"`
	Ambiguous []string `json:"ambiguous"`
}

func checkSectionRefs(t *testing.T, d *Doc, index []Section, path string) {
	t.Helper()
	var refs []sectionRef
	if err := json.Unmarshal([]byte(readFile(t, path)), &refs); err != nil {
		t.Fatal(err)
	}
	paths := func(ss []Section) (out []string) {
		for _, s := range ss {
			out = append(out, s.Path)
		}
		return out
	}
	for _, r := range refs {
		s, _, err := ResolveSection(d, r.Ref)
		var se *SectionError
		switch {
		case r.Missing:
			if !errors.As(err, &se) || se.Ambiguous || !slices.Equal(se.Candidates, index) {
				t.Errorf("%q = %+v %v, want missing with every section", r.Ref, s, err)
			}
		case r.Ambiguous != nil:
			if !errors.As(err, &se) || !se.Ambiguous || !slices.Equal(paths(se.Candidates), r.Ambiguous) {
				t.Errorf("%q = %+v %v, want ambiguous %q", r.Ref, s, err, r.Ambiguous)
			}
		default:
			if err != nil || s.Path != r.Want {
				t.Errorf("%q = %q %v, want %q", r.Ref, s.Path, err, r.Want)
			}
		}
	}
}

func TestSectionsOfAnEmptyDoc(t *testing.T) {
	d := &Doc{SchemaVersion: SchemaVersion}
	if got := Sections(d); got == nil || len(got) != 0 {
		t.Fatalf("sections = %#v", got)
	}
	var se *SectionError
	if _, _, err := ResolveSection(d, "x"); !errors.As(err, &se) || se.Candidates == nil {
		t.Fatalf("resolve = %v", err)
	}
}

// A bare [KEY] resolves only through a resolver, and canonical Markdown never
// turns literal text into a reference.
func TestBareKeys(t *testing.T) {
	d := fromMD(t, "[ENG-7] and [ENG-9]")
	refs := References(d)
	if len(refs) != 1 || refs[0].TargetID != testIssueID {
		t.Fatalf("refs = %+v", refs)
	}
	if md := ToMarkdown(d); md != "[ENG-7](nucleus://issue/"+testIssueID+") and \\[ENG-9\\]\n" {
		t.Errorf("markdown = %q", md)
	}
	// Without a resolver it is text.
	plain, err := FromMarkdown("[ENG-7]", nil)
	if err != nil || len(References(plain)) != 0 || ToMarkdown(plain) != "\\[ENG-7\\]\n" {
		t.Fatalf("no resolver = %q %v", ToMarkdown(plain), err)
	}
	// Read back, the escaped text stays text although it now resolves.
	again := fromMD(t, ToMarkdown(plain))
	if len(References(again)) != 0 {
		t.Errorf("literal text became a reference")
	}
	// A defined reference link wins over the key.
	linked := fromMD(t, "[ENG-7]\n\n[ENG-7]: https://example.com\n")
	if len(References(linked)) != 0 || !strings.Contains(ToMarkdown(linked), "(https://example.com)") {
		t.Errorf("reference link = %q", ToMarkdown(linked))
	}
}
