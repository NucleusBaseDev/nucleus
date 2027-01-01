package kb_test

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
)

// orderedNames are the names in testdata/name-order.json, in the order both
// the server and the web app (nameOrder.test.ts) have to give them.
func orderedNames(t testing.TB) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/name-order.json")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil || len(names) < 50 {
		t.Fatalf("%d names, %v", len(names), err)
	}
	return names
}

func compare(a, b string) int { return kb.CompareNames(kb.FoldName(a), kb.FoldName(b)) }

func TestCompareNames(t *testing.T) {
	names := orderedNames(t)
	for i, a := range names {
		for j, b := range names {
			if got, want := compare(a, b), sign(i-j); got != want {
				t.Errorf("compare(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}
}

// Every list of a folder gives that order, whatever the order its items were
// made in, and small pages of a list neither miss nor repeat an item. Any of
// the cursors may come from before a change of the order: it is an id.
func TestListsFollowNameOrder(t *testing.T) {
	e := newEnv(t)
	want := orderedNames(t)
	in := e.folder(e.home, "Many")
	for _, i := range rand.New(rand.NewPCG(1, 2)).Perm(len(want)) {
		e.folder(in, want[i])
		e.setTemplate(e.page(in, want[i]), true)
	}
	for _, limit := range []int{1, 3, 7, 200} {
		folders, pages := e.walk(in, limit)
		if !slices.Equal(folders, want) {
			t.Errorf("folders, %d at a time = %q", limit, folders)
		}
		if !slices.Equal(pages, want) {
			t.Errorf("pages, %d at a time = %q", limit, pages)
		}
	}
	var folders, pages, templates []string
	tree := e.tree()
	for _, f := range tree.Folders {
		if f.ParentID != nil && *f.ParentID == in {
			folders = append(folders, f.Name)
		}
	}
	for _, p := range tree.Pages {
		pages = append(pages, p.Name)
	}
	for _, p := range e.templates(root) {
		templates = append(templates, p.Name)
	}
	for list, got := range map[string][]string{"tree folders": folders, "tree pages": pages, "templates": templates} {
		if !slices.Equal(got, want) {
			t.Errorf("%s = %q", list, got)
		}
	}
}

// walk lists a folder to its end, limit items at a time.
func (e *env) walk(folderID string, limit int) (folders, pages []string) {
	e.t.Helper()
	var after kb.ChildRef
	for range 1000 {
		l, ok, err := e.r.ListFolder(e.t.Context(), root, e.org, folderID, after, limit)
		if err != nil || !ok {
			e.t.Fatalf("after %v: %v %v", after, ok, err)
		}
		for _, f := range l.Folders {
			folders = append(folders, f.Name)
			after = kb.ChildRef{Kind: kb.KindFolder, ID: f.ID}
		}
		for _, p := range l.Pages {
			pages = append(pages, p.Name)
			after = kb.ChildRef{Kind: kb.KindPage, ID: p.ID}
		}
		if !l.More {
			return folders, pages
		}
	}
	e.t.Fatalf("%d at a time never ends", limit)
	return nil, nil
}

// Templates and skills go folder by folder, as the tree does: the path is not
// one long name, in which "2 Plan B" would come before "2 Plan/Old".
func TestPathsFollowNameOrder(t *testing.T) {
	e := newEnv(t)
	skills := e.folder(e.home, "Skills")
	release, plan := e.folder(skills, "10 Release"), e.folder(skills, "2 Plan")
	for _, in := range []string{release, e.folder(skills, "2 Plan B"), e.folder(plan, "Old"), plan, skills} {
		for _, name := range []string{"Step 10", "Step 9"} {
			e.setTemplate(e.page(in, name), true)
		}
	}
	want := []string{"Step 9", "Step 10", "2 Plan/Step 9", "2 Plan/Step 10", "2 Plan/Old/Step 9", "2 Plan/Old/Step 10",
		"2 Plan B/Step 9", "2 Plan B/Step 10", "10 Release/Step 9", "10 Release/Step 10"}
	var got []string
	for _, s := range e.skills() {
		got = append(got, path.Join(s.Path, s.Name))
	}
	if !slices.Equal(got, want) {
		t.Errorf("skills = %q", got)
	}
	got = nil
	for _, p := range e.templates(root) {
		got = append(got, strings.TrimPrefix(path.Join(p.FolderPath, p.Name), "Skills/"))
	}
	if !slices.Equal(got, want) {
		t.Errorf("templates = %q", got)
	}
}

func sign(n int) int { return max(-1, min(1, n)) }

// A list and its cursor need a total order: whatever the names, two of them
// compare the same both ways round, and three never go in a circle.
func FuzzCompareNames(f *testing.F) {
	names := orderedNames(f)
	rng := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		pick := func() string { return names[rng.IntN(len(names))] }
		f.Add(pick(), pick()+pick(), pick())
	}
	f.Add("1\u030110", "1", "110")
	f.Add("0\u0301", "0", "00\u0301")
	f.Add("\xff1", "\xff01", "\ufffd1")
	f.Fuzz(func(t *testing.T, a, b, c string) {
		in := []string{a, b, c}
		for _, x := range in {
			for _, y := range in {
				got := kb.CompareNames(x, y)
				if got != -kb.CompareNames(y, x) || (got == 0) != (x == y) {
					t.Fatalf("compare(%q, %q) = %d, the other way %d", x, y, got, kb.CompareNames(y, x))
				}
			}
		}
		slices.SortFunc(in, kb.CompareNames)
		if kb.CompareNames(in[0], in[1]) > 0 || kb.CompareNames(in[1], in[2]) > 0 || kb.CompareNames(in[0], in[2]) > 0 {
			t.Fatalf("%q go in a circle", in)
		}
	})
}
