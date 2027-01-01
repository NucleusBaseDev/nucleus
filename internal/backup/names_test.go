package backup

import (
	"path"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
)

func TestSafeName(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"Release plan", "Release plan"},
		{"Ünïcode 日本語 🎉", "Ünïcode 日本語 🎉"},
		{"Cafe\u0301", "Caf\u00e9"}, // one Unicode form
		{`a/b\c:d*e?f"g<h>i|j`, "a_b_c_d_e_f_g_h_i_j"},
		{"tab\tline\nnul\x00del\x7f\u0085", "tab_line_nul_del__"},
		{"bad \xff byte", "bad _ byte"},
		{"no\u0378 such\uffff character\ufdd0\U000e0080", "no_ such_ character__"},
		{"family 👨\u200d👩\u200d👧, private \ue000", "family 👨\u200d👩\u200d👧, private \ue000"},
		{" . lead and trail. . ", "lead and trail"},
		{"\u200b\u00a0wide\u3000", "wide"},
		{".gitignore", "gitignore"},
		{"..", "untitled"},
		{".", "untitled"},
		{"", "untitled"},
		{"../../etc/passwd", "_.._etc_passwd"},
		{`C:\Windows`, "C__Windows"},
		{"CON", "_CON"},
		{"nul.txt", "_nul.txt"},
		{"com1", "_com1"},
		{"COM¹.log", "_COM¹.log"},
		{"Lpt9 .x", "_Lpt9 .x"},
		{"conin$", "_conin$"},
		{"Console", "Console"},
		{"COM10", "COM10"},
		{"auxiliary.nul", "auxiliary.nul"},
	} {
		if got := safeName(c.name, 200); got != c.want {
			t.Errorf("safeName(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSafeNameIsCutBetweenCharacters(t *testing.T) {
	for _, name := range []string{strings.Repeat("日", 50), strings.Repeat("🎉", 50), strings.Repeat("a", 300), strings.Repeat("x.", 60), "CON" + strings.Repeat(" ", 90) + ".x", "CON" + strings.Repeat(" ", 90) + "x"} {
		for limit := 20; limit < 90; limit++ {
			got := safeName(name, limit)
			if len(got) > limit || got == "" || !utf8.ValidString(got) || reservedName.MatchString(got) || trimmed(rune(got[len(got)-1])) {
				t.Fatalf("safeName(%q, %d) = %q (%d bytes)", name, limit, got, len(got))
			}
		}
	}
}

// Whatever the name, it is one element of a path below the folder.
func FuzzSafeName(f *testing.F) {
	for _, s := range []string{"..", "../x", "a/../..", `..\..`, "/abs", "C:", "\x00", ". .", "CON"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		got := safeName(name, maxName)
		if got == "" || len(got) > maxName || path.Join("d", got) != "d/"+got || strings.ContainsAny(got, `/\:`) ||
			reservedName.MatchString(got) {
			t.Fatalf("safeName(%q) = %q", name, got)
		}
	})
}

const (
	idA = "01980000-0000-7000-8000-0000aaaaaaaa"
	idB = "01980000-0000-7000-8000-0000bbbbbbbb"
	idC = "01980000-0000-7000-8000-0000cccccccc"
)

func TestFileNames(t *testing.T) {
	page := func(id, name string) entry { return entry{id, name, pageExt, maxName} }
	folder := func(id, name string) entry { return entry{id, name, "", maxName} }
	long := strings.Repeat("long ", 30)
	for _, c := range []struct {
		name    string
		entries []entry
		want    map[string]string
	}{
		{"a page and a folder with one name", []entry{page(idA, "Plan"), folder(idB, "Plan")}, map[string]string{idA: "Plan.md", idB: "Plan"}},
		{"a folder named like a page's file", []entry{page(idA, "Plan"), folder(idB, "Plan.md")},
			map[string]string{idA: "Plan~aaaaaaaa.md", idB: "Plan.md~bbbbbbbb"}},
		{"the unchanged name stays", []entry{page(idA, "a?b"), page(idB, "a_b"), page(idC, "a*b")},
			map[string]string{idA: "a_b~aaaaaaaa.md", idB: "a_b.md", idC: "a_b~cccccccc.md"}},
		{"case", []entry{folder(idA, "Team"), folder(idB, "TEAM")}, map[string]string{idA: "Team~aaaaaaaa", idB: "TEAM~bbbbbbbb"}},
		{"Unicode form", []entry{folder(idA, "Caf\u00e9"), folder(idB, "CAFE\u0301")},
			map[string]string{idA: "Caf\u00e9", idB: "CAF\u00c9~bbbbbbbb"}},
		{"cut to the same name", []entry{page(idA, long+"1"), page(idB, long+"2")}, map[string]string{
			idA: strings.Repeat("long ", 13) + "lon~aaaaaaaa.md", idB: strings.Repeat("long ", 13) + "lon~bbbbbbbb.md"}},
		{"a name in use", []entry{folder(idA, "readme.MD"), folder(idB, "x")}, map[string]string{idA: "readme.MD~aaaaaaaa", idB: "x"}},
		{"a real name like a suffixed one", []entry{page(idA, "a?"), page(idB, "a*"), page(idC, "a_~aaaaaaaa")}, map[string]string{
			idA: "a_~" + strings.ReplaceAll(idA, "-", "") + ".md", idB: "a_~bbbbbbbb.md", idC: "a_~aaaaaaaa.md"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for range 2 { // the order doesn't matter
				got := fileNames(c.entries, indexName)
				keys := map[string]bool{}
				for id, want := range c.want {
					if got[id] != want {
						t.Errorf("%s = %q, want %q", id, got[id], want)
					}
					if len(got[id]) > maxName || keys[kb.FoldName(got[id])] {
						t.Errorf("%q is too long or used twice", got[id])
					}
					keys[kb.FoldName(got[id])] = true
				}
				for i, j := 0, len(c.entries)-1; i < j; i, j = i+1, j-1 {
					c.entries[i], c.entries[j] = c.entries[j], c.entries[i]
				}
			}
		})
	}
}
