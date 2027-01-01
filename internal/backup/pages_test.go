package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
)

// fakeSet is an organization with one workspace, and what is written of it.
type fakeSet struct {
	folders []Folder
	pages   []Page
	content map[string]string // by page id, "" for a short text
	files   map[string]string
	refuse  func(rel string) bool
}

const paragraph = `{"schemaVersion":1,"content":[{"type":"paragraph","attrs":{"id":"01980000-0000-7000-8000-000000000001"},"content":[{"type":"text","text":"Text"}]}]}`

func (s *fakeSet) Workspaces(context.Context) ([]Named, error) { return []Named{{"ws", "Team"}}, nil }
func (s *fakeSet) Tree(context.Context, string) ([]Folder, []Page, error) {
	return s.folders, s.pages, nil
}
func (s *fakeSet) Content(_ context.Context, id string) (json.RawMessage, error) {
	if c := s.content[id]; c != "" {
		return json.RawMessage(c), nil
	}
	return json.RawMessage(paragraph), nil
}
func (s *fakeSet) File(_ context.Context, id string) (File, bool, error) {
	return File{Path: "orgs/o/files/" + id, Name: "plan.pdf"}, true, nil
}

func (s *fakeSet) write(t *testing.T) (*Pages, error) {
	t.Helper()
	s.files = map[string]string{}
	org := Named{"o", "Acme"}
	p := NewPages([]Named{org}, func(rel string, content []byte) error {
		if s.refuse != nil && s.refuse(rel) {
			return errors.New("refused")
		}
		if _, ok := s.files[rel]; ok {
			return fmt.Errorf("%s is written twice", rel)
		}
		s.files[rel] = string(content)
		return nil
	})
	if err := p.WriteOrg(t.Context(), org, s); err != nil {
		return p, err
	}
	return p, p.Finish()
}

func (s *fakeSet) paths() []string { return slices.Sorted(maps.Keys(s.files)) }

func TestPagesLayout(t *testing.T) {
	s := &fakeSet{
		folders: []Folder{{"home", "", "Home"}, {"f1", "home", "Plans"}, {"f2", "f1", "2027"}, {"f3", "gone", "Lost"}, {"f4", "home", "Empty"}},
		pages:   []Page{{"p1", "home", "Plans"}, {"p2", "f2", "Q1: goals?"}, {"p3", "gone", "Stray"}, {"p4", "f3", "Inside"}},
	}
	p, err := s.write(t)
	if err != nil || p.Missing() != 0 {
		t.Fatalf("missing %d, %v", p.Missing(), err)
	}
	want := []string{"pages/Acme/Team/Lost/Inside.md", "pages/Acme/Team/Plans.md", "pages/Acme/Team/Plans/2027/Q1_ goals_.md",
		"pages/Acme/Team/Stray.md", "pages/README.md"}
	if got := s.paths(); !slices.Equal(got, want) {
		t.Fatalf("files = %q\nwant %q", got, want)
	}
	if got := s.files["pages/Acme/Team/Plans.md"]; got != "Text\n" {
		t.Fatalf("page = %q", got)
	}
	index := s.files["pages/README.md"]
	if !strings.Contains(index, "- `pages/Acme/Team/Plans/2027/Q1_ goals_`: Q1: goals?\n") || strings.Count(index, "\n- ") != 1 {
		t.Fatalf("index:\n%s", index)
	}
}

// However deep or long, every path fits, is used once whatever the case, and
// stays in the workspace's folder.
func TestPagesInDeepFolders(t *testing.T) {
	s := &fakeSet{folders: []Folder{{"home", "", "Home"}}}
	parent := "home"
	for i := range 60 {
		f := Folder{uuid.NewV7().String(), parent, strings.Repeat("日本", 20) + fmt.Sprint(i)}
		if i%2 == 0 {
			f.Name = "short"
		}
		s.folders = append(s.folders, f)
		for _, name := range []string{strings.Repeat("x", 50), strings.Repeat("🎉", 50), "A", "a?", "a*"} {
			s.pages = append(s.pages, Page{uuid.NewV7().String(), f.ID, name})
		}
		parent = f.ID
	}
	if p, err := s.write(t); err != nil || p.Missing() != 0 {
		t.Fatalf("missing %d, %v", p.Missing(), err)
	}
	if len(s.files) != len(s.pages)+1 {
		t.Fatalf("%d files for %d pages", len(s.files), len(s.pages))
	}
	seen := map[string]bool{}
	for _, rel := range s.paths() {
		key := kb.FoldName(rel)
		if len(rel) > maxPath || seen[key] || path.Clean(rel) != rel || rel != "pages/README.md" && !strings.HasPrefix(rel, "pages/Acme/Team/") {
			t.Errorf("bad path %q (%d bytes)", rel, len(rel))
		}
		seen[key] = true
	}
	first := s.paths()
	slices.Reverse(s.folders)
	slices.Reverse(s.pages)
	if _, err := s.write(t); err != nil || !slices.Equal(first, s.paths()) {
		t.Fatalf("another order gave other paths: %v", err)
	}
	if index := s.files["pages/README.md"]; !strings.Contains(index, ", from `pages/Acme/Team/") {
		t.Fatalf("the index doesn't say where a deep folder was:\n%s", index[:2000])
	}
}

func TestPagesThatCannotBeRendered(t *testing.T) {
	block := `{"schemaVersion":1,"content":[{"type":"%s","attrs":{"id":"01980000-0000-7000-8000-000000000001"}}]}`
	s := &fakeSet{
		folders: []Folder{{"home", "", "Home"}, {"x", "y", "X"}, {"y", "x", "Y"}},
		pages:   []Page{{"p1", "home", "Good"}, {"p2", "home", "Torn"}, {"p3", "home", "New *kind*"}, {"p4", "x", "In a loop"}},
		content: map[string]string{"p2": `{"schemaVersion":1,`, "p3": fmt.Sprintf(block, "hologram")},
	}
	p, err := s.write(t)
	if err != nil || p.Missing() != 3 {
		t.Fatalf("missing %d, %v", p.Missing(), err)
	}
	if got := s.paths(); !slices.Equal(got, []string{"pages/Acme/Team/Good.md", "pages/README.md"}) {
		t.Fatalf("files = %q", got)
	}
	for _, want := range []string{"- Torn (`p2`), in `pages/Acme/Team`\n", "- New \\*kind\\* (`p3`), in", "- Pages in folders of `pages/Acme/Team` that could not be read: 1"} {
		if !strings.Contains(s.files["pages/README.md"], want) {
			t.Errorf("the index lacks %q:\n%s", want, s.files["pages/README.md"])
		}
	}
}

func TestPageWhoseNameIsRefused(t *testing.T) {
	file := "01980000-0000-7000-8000-00000000000f"
	s := &fakeSet{
		folders: []Folder{{"home", "", "Home"}},
		pages:   []Page{{"p1", "home", "Odd"}},
		content: map[string]string{"p1": `{"schemaVersion":1,"content":[{"type":"attachment","attrs":{"id":"01980000-0000-7000-8000-000000000001","fileId":"` + file + `"}}]}`},
		refuse:  func(rel string) bool { return strings.HasSuffix(rel, "Odd.md") },
	}
	if p, err := s.write(t); err != nil || p.Missing() != 0 {
		t.Fatalf("missing %d, %v", p.Missing(), err)
	}
	// The links start from the file's own place.
	if got := s.files["pages/_other/p1.md"]; !strings.Contains(got, "(../../orgs/o/files/"+file+") (read-only): plan.pdf") {
		t.Fatalf("files %q, page:\n%s", s.paths(), got)
	}
	if !strings.Contains(s.files["pages/README.md"], "- `pages/_other/p1`: Odd\n") {
		t.Fatalf("index:\n%s", s.files["pages/README.md"])
	}
	s.refuse = func(string) bool { return true } // a full disk
	if _, err := s.write(t); err == nil {
		t.Fatal("a disk that takes no file didn't fail the backup")
	}
}

func TestPagesOfASetWithout(t *testing.T) {
	s := &fakeSet{folders: []Folder{{"home", "", "Home"}}}
	if _, err := s.write(t); err != nil || len(s.files) != 0 {
		t.Fatalf("files %q, %v", s.paths(), err)
	}
}
