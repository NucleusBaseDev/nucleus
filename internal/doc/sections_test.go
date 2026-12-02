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
	type golden struct {
		Level    int    `json:"level"`
		Text     string `json:"text"`
		Path     string `json:"path"`
		Markdown string `json:"markdown"`
	}
	type ref struct {
		Ref       string   `json:"ref"`
		Want      string   `json:"want"`
		Missing   bool     `json:"missing"`
		Ambiguous []string `json:"ambiguous"`
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			d := fromMD(t, readFile(t, filepath.Join(dir, "doc.md")))
			index := Sections(d)
			var got []golden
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
				got = append(got, golden{s.Level, s.Text, s.Path, ToMarkdown(&Doc{SchemaVersion: SchemaVersion, Content: blocks})})
			}
			want := filepath.Join(dir, "want.json")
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

			var refs []ref
			if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, "refs.json"))), &refs); err != nil {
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
		})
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

func TestCheckMarkdown(t *testing.T) {
	r := strings.Repeat
	nestedList := func(n int) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(r("  ", i) + "- a\n")
		}
		return b.String()
	}
	ok := map[string]string{
		"empty":                    "",
		"at the size limit":        r("a", MaxMarkdownBytes),
		"quotes at the limit":      r(">", MaxNesting) + " a",
		"lists at the limit":       nestedList(MaxNesting),
		"toggles at the limit":     r("<details>\n", MaxNesting) + r("</details>\n", MaxNesting),
		"many sibling toggles":     r("<details>\n<summary>a</summary>\n</details>\n\n", 500),
		"quoted sibling toggles":   r("> <details>\n> a\n> </details>\n\n", 500),
		"sibling directives":       r(":::note\na\n:::\n", 500),
		"deep code in a fence":     "```yaml\n" + r(" ", 400) + "- a\n" + r("[", 500) + "\n<details>\n```\n",
		"fence in a quote":         "> ```\n> " + r("[", 500) + "\n> ```\n",
		"fence in a list":          "- ```\n  " + r("(", 500) + "\n  ```\n",
		"brackets across blocks":   r("[a\n\n", 500),
		"escaped brackets":         r(`\[`, 500),
		"some open brackets":       r("| ( [ |\n", 200),
		"fence under a list item":  "1. step\n\n   ```\n   " + r("[", 500) + "\n   ```\n",
		"fence after a comment":    "<!-- note -->\n```\n" + r("[", 500) + "\n```\n",
		"fence after raw HTML":     "<br>\n\n```\n" + r("[", 500) + "\n```\n",
		"balanced brackets":        r("[a](u) ", 5000),
		"rules":                    r("- - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - -\n\n", 3),
		"long rule":                r("*", 500),
		"indented text, no marker": r(" ", 500) + "a",
	}
	for name, md := range ok {
		if err := CheckMarkdown(md); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if name != "at the size limit" {
			if _, err := Convert(nil, md, nil); err != nil {
				t.Errorf("%s: convert: %v", name, err)
			}
		}
	}
	if err := CheckMarkdown(r("a", MaxMarkdownBytes+1)); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Errorf("oversized = %v", err)
	}
	if _, err := Convert(nil, r("a", MaxMarkdownBytes+1), nil); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Errorf("oversized convert = %v", err)
	}
	deep := map[string]string{
		"quotes":             r(">", MaxNesting+1) + " a",
		"spaced quotes":      r("> ", 100000),
		"one-line lists":     r("- ", MaxNesting+1) + "a",
		"ordered lists":      r("1. ", MaxNesting+1) + "a",
		"indented lists":     nestedList(MaxNesting + 1),
		"toggles":            r("<details>\n", MaxNesting+1),
		"directives":         r(":::a\n", MaxNesting+1),
		"quoted closers":     r("<details>\n> </details>\n", MaxNesting+1),
		"fenced closers":     r("<details>\n```\n</details>\n```\n", MaxNesting+1),
		"open brackets":      r("[", maxOpenBrackets+1),
		"open images":        r("![a ", maxOpenBrackets+1),
		"open destinations":  r("[a](", 100000),
		"after a fence":      "```\n```\n" + r(">", 70),
		"a fence in a quote": "> ```\n" + r("- ", 70) + "a",
		"a fence in a list":  "- ```\n" + r("[", 300),
		"markers in code":    "```\n" + r(">", maxLineMarkers+1) + "\n```",
		"carriage returns":   r("<details>\r", MaxNesting+1),
		// Lines the parser reads as Markdown that a looser scan took for code.
		"a new item ends a list's fence":  "- ```\n" + r("- ", 900) + "a",
		"an indented fence":               "    ```\n\n" + r("- ", 200) + "a",
		"a fence in a comment":            "<!--\n```\n-->\n\n" + r("- ", 200) + "a",
		"brackets after a comment":        "<!--\n```\n-->\n\n" + r("[a](", 20000),
		"a fence in raw HTML":             "<div>\n```\n\n" + r("- ", 200) + "a",
		"a fence in a later pre":          "text\n<br>\n<pre>\n\n```\n</pre>\n\n" + r("- ", 200) + "a",
		"a number that continues text":    "text\n2. ```\n   " + r("- ", 200) + "a",
		"a closer indented as code":       "```\n      ```\n```\n" + r("- ", 200) + "a",
		"a closer with a no-break space":  "```\n```\u00a0\n```\n" + r("- ", 200) + "a",
		"a quote ended in a list":         "- > ```\n> x\n>    " + r("- ", 200) + "a",
		"a dedent within an indented one": "  ```\ncode\n  ```\n  " + r("- ", 200) + "a",
		"a quote below a list's fence":    "1. ```\n  > " + r("[a](", 300),
		"a bare quote ends a list":        "- ~~~\n>\n> " + r("[a](", 300),
		"a tab after a list marker":       "- -\t```\n\t" + r("- ", 200) + "a",
		"a list's fence inside quotes":    ">>- ```\n" + r("> ", 100) + "a",
	}
	for name, md := range deep {
		var ve *ValidationError
		if err := CheckMarkdown(md); !errors.As(err, &ve) {
			t.Errorf("%s: %v, want too deep", name, err)
		}
	}
	// The converter holds quotes and lists to the limit too, whatever the line
	// scan lets through.
	for name, md := range map[string]string{
		"quotes": r(">", MaxNesting) + " a",
		"lists":  nestedList(MaxNesting),
		"mixed":  r("> - ", MaxNesting/2) + "a",
	} {
		if _, err := FromMarkdown(md, nil); err != nil {
			t.Errorf("%s at the limit: %v", name, err)
		}
	}
	for name, md := range map[string]string{
		"quotes":               r(">", MaxNesting+1) + " a",
		"callouts":             r("> [!NOTE]\n", 1) + r(">", MaxNesting+1) + " a",
		"lists":                nestedList(MaxNesting + 1),
		"ordered":              r("1. ", MaxNesting+1) + "a",
		"mixed":                r("> - ", MaxNesting/2) + "> a",
		"a list under toggles": r("<details>\n", MaxNesting) + "- a\n",
	} {
		var ve *ValidationError
		if d, err := FromMarkdown(md, nil); !errors.As(err, &ve) {
			t.Errorf("%s past the limit = %v, %v", name, d != nil, err)
		}
	}
	// The converter stops by itself where the line scan is misled (a closing
	// tag inside raw HTML closes nothing).
	var ve *ValidationError
	if _, err := FromMarkdown(r("<details>\n<div>\n</details>\n\n", 200), nil); !errors.As(err, &ve) {
		t.Errorf("hidden nesting = %v", err)
	}
}

func TestMarkdownComplexityLimit(t *testing.T) {
	hostile := strings.Repeat("[a](<) ", 8192)
	if len(hostile) >= MaxMarkdownBytes {
		t.Fatal("fixture exceeds byte limit")
	}
	if err := CheckMarkdown(hostile); !errors.Is(err, ErrMarkdownTooComplex) {
		t.Fatalf("hostile input: %v", err)
	}
	if _, err := Convert(nil, hostile, nil); !errors.Is(err, ErrMarkdownTooComplex) {
		t.Fatalf("conversion: %v", err)
	}
	code := "```\n" + strings.Repeat("[a](<) ", 8192) + "\n```\n"
	if _, err := Convert(nil, code, nil); err != nil {
		t.Fatalf("fenced literal rejected: %v", err)
	}
}

func TestMarkdownWorkEmptyListContinuations(t *testing.T) {
	for _, marker := range []string{"*", "1."} {
		md := "text\n" + strings.Repeat("[a](<) \n"+marker+"\n", 4000)
		if err := CheckMarkdown(md); !errors.Is(err, ErrMarkdownTooComplex) {
			t.Fatalf("continuations with %q: %v", marker, err)
		}
	}
	if err := CheckMarkdown(strings.Repeat("* ordinary item\n", 4000)); err != nil {
		t.Fatalf("independent list items: %v", err)
	}
}

func TestCheckMarkdownSeparateQuotedToggles(t *testing.T) {
	md := strings.Repeat("> <details>\n\n", MaxNesting+1)
	if err := CheckMarkdown(md); err != nil {
		t.Fatalf("separate quotes rejected: %v", err)
	}
}
