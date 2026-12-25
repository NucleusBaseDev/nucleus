package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// org_list pagination over in-memory stores: many shapes of organizations,
// workspaces and projects, which real commands cannot all make yet (an
// organization has one workspace in v0).

type fakeOrgStore struct {
	org.Store
	orgs       []org.RegistryOrg
	workspaces map[string][]org.Workspace
}

func (f *fakeOrgStore) Orgs(context.Context) ([]org.RegistryOrg, error) { return f.orgs, nil }

func (f *fakeOrgStore) RootAccess(context.Context) (bool, error) { return true, nil }

func (f *fakeOrgStore) OrgFile(_ context.Context, id string) (org.Org, []org.Workspace, bool, error) {
	for _, o := range f.orgs {
		if o.ID == id {
			return org.Org{ID: id, Name: o.Name}, f.workspaces[id], true, nil
		}
	}
	return org.Org{}, nil, false, nil
}

type fakeIssuesStore struct {
	issues.Store
	projects map[string][]issues.Project // by workspace
}

func (f *fakeIssuesStore) WorkspaceLive(context.Context, string, string) (bool, error) {
	return true, nil
}

func (f *fakeIssuesStore) Projects(_ context.Context, _, ws, after string, limit int) ([]issues.Project, error) {
	ps := f.projects[ws]
	if after != "" {
		i := slices.IndexFunc(ps, func(p issues.Project) bool { return p.ID == after })
		if i < 0 {
			return nil, nil
		}
		ps = ps[i+1:]
	}
	return ps[:min(limit, len(ps))], nil
}

type shape struct {
	orgs   *fakeOrgStore
	issues *fakeIssuesStore
	// want is every entry, in order: "org", "org/ws" or "org/ws/project".
	want []string
}

func build(orgCount int, workspaces, projects func() int, name func() string) shape {
	s := shape{
		orgs:   &fakeOrgStore{workspaces: map[string][]org.Workspace{}},
		issues: &fakeIssuesStore{projects: map[string][]issues.Project{}},
	}
	for range orgCount {
		o := org.RegistryOrg{ID: uuid.NewV7().String(), Name: name()}
		s.orgs.orgs = append(s.orgs.orgs, o)
		n := workspaces()
		if n == 0 {
			s.want = append(s.want, o.ID)
		}
		for range n {
			w := org.Workspace{ID: uuid.NewV7().String(), Name: name(), KBEnabled: true}
			s.orgs.workspaces[o.ID] = append(s.orgs.workspaces[o.ID], w)
			m := projects()
			if m == 0 {
				s.want = append(s.want, o.ID+"/"+w.ID)
			}
			for i := range m {
				p := issues.Project{ID: uuid.NewV7().String(), Name: name(), KeyPrefix: fmt.Sprintf("P%d", i)}
				s.issues.projects[w.ID] = append(s.issues.projects[w.ID], p)
				s.want = append(s.want, o.ID+"/"+w.ID+"/"+p.ID)
			}
		}
	}
	return s
}

func (s shape) adapter() *adapter {
	return &adapter{org: org.NewReader(s.orgs), issues: issues.NewReader(s.issues)}
}

var rootToken = org.TokenInfo{AccessToken: org.AccessToken{UserID: org.RootUserID, Name: "t"}, Username: "root", Root: true}

// walk reads every page and returns the entries seen and the page count.
func walk(t *testing.T, a *adapter) (got []string, pages int) {
	t.Helper()
	cursor := ""
	for {
		l, err := a.listPage(context.Background(), rootToken, "", cursor)
		if err != nil {
			t.Fatalf("page %d: %v", pages+1, err)
		}
		pages++
		b, _ := json.Marshal(l)
		if len(b) > orgListBudget {
			t.Fatalf("page %d is %d bytes", pages, len(b))
		}
		for _, o := range l.Orgs {
			if len(o.Workspaces) == 0 {
				got = append(got, o.ID)
			}
			for _, w := range o.Workspaces {
				if len(w.Projects) == 0 {
					got = append(got, o.ID+"/"+w.ID)
				}
				for _, p := range w.Projects {
					got = append(got, o.ID+"/"+w.ID+"/"+p.ID)
				}
			}
		}
		if cursor = l.NextCursor; cursor == "" {
			return got, pages
		}
		if len(l.Orgs) == 0 || len(cursor) > maxCursorLen || pages > 10_000 {
			t.Fatalf("page %d makes no progress (cursor %d bytes)", pages, len(cursor))
		}
	}
}

func fixed(n int) func() int { return func() int { return n } }

func long(n int) func() string { return func() string { return strings.Repeat("n", n) } }

func TestOrgListPages(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	random := func(max int) func() int { return func() int { return rng.IntN(max + 1) } }
	for what, s := range map[string]shape{
		"one split workspace":        build(1, fixed(1), fixed(700), long(200)),
		"many empty organizations":   build(900, fixed(0), fixed(0), long(80)),
		"many empty workspaces":      build(3, fixed(250), fixed(0), long(80)),
		"workspaces of one project":  build(4, fixed(60), fixed(1), long(200)),
		"escaped names":              build(2, fixed(3), fixed(80), func() string { return strings.Repeat("<&\"é", 50) }),
		"mixed":                      build(40, random(4), random(30), func() string { return strings.Repeat("x", 1+rng.IntN(200)) }),
		"several fetches per budget": build(1, fixed(2), fixed(230), long(1)),
	} {
		got, pages := walk(t, s.adapter())
		if !slices.Equal(got, s.want) {
			t.Errorf("%s: %d entries over %d pages, want %d in order", what, len(got), pages, len(s.want))
		}
		if what != "several fetches per budget" && pages < 2 {
			t.Errorf("%s: one page", what)
		}
	}
}

func TestOrgListSplitRepeatsTheOrganization(t *testing.T) {
	s := build(1, fixed(1), fixed(300), long(200))
	a := s.adapter()
	first, err := a.listPage(context.Background(), rootToken, "", "")
	if err != nil || first.NextCursor == "" {
		t.Fatalf("first = %v %q", err, first.NextCursor)
	}
	second, err := a.listPage(context.Background(), rootToken, "", first.NextCursor)
	if err != nil || second.Orgs[0].ID != first.Orgs[0].ID || second.Orgs[0].Workspaces[0].ID != first.Orgs[0].Workspaces[0].ID {
		t.Fatalf("second = %v", err)
	}
	// What the cursor points at is gone.
	s.orgs.workspaces[first.Orgs[0].ID] = nil
	_, err = a.listPage(context.Background(), rootToken, "", first.NextCursor)
	if e := pipeline.AsError(err); e == nil || e.Code != pipeline.CodeValidation {
		t.Fatalf("workspace gone = %v", err)
	}
	s.orgs.orgs = nil
	_, err = a.listPage(context.Background(), rootToken, "", first.NextCursor)
	if e := pipeline.AsError(err); e == nil || e.Code != pipeline.CodeValidation {
		t.Fatalf("organization gone = %v", err)
	}
}

// An actor sees only what access allows (AD-4): in v0, nothing without root.
func TestOrgListFiltersByAccess(t *testing.T) {
	a := build(3, fixed(1), fixed(2), long(10)).adapter()
	member := org.TokenInfo{AccessToken: org.AccessToken{UserID: uuid.NewV7().String(), Name: "t"}, Username: "arjun"}
	l, err := a.listPage(context.Background(), member, "", "")
	if b, _ := json.Marshal(l); err != nil || string(b) != `{"orgs":[]}` {
		t.Fatalf("non-root = %s %v", b, err)
	}
}

func TestDecodeCursor(t *testing.T) {
	id := uuid.NewV7().String()
	for _, c := range []listCursor{{Org: id}, {Org: id, Workspace: id}, {Org: id, Workspace: id, After: id}} {
		got, err := decodeCursor(c.encode())
		if err != nil || got != c {
			t.Errorf("%+v = %+v %v", c, got, err)
		}
	}
	for _, c := range []listCursor{{}, {Org: "x"}, {Org: id, After: id}, {Org: id, Workspace: "x"}, {Org: id, Workspace: id, After: "x"}} {
		if _, err := decodeCursor(c.encode()); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
	for _, s := range []string{"%", "e30x", "bnVsbA", "eyJ4IjoxfQ", strings.Repeat("a", maxCursorLen+1)} {
		if _, err := decodeCursor(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}
