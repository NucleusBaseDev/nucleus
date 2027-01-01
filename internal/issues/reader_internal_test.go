package issues

import (
	"context"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// limitStore records the limits the Reader asks the store for.
type limitStore struct {
	Store
	limits []int
}

func (s *limitStore) WorkspaceLive(context.Context, string, string) (bool, error) { return true, nil }
func (s *limitStore) Projects(_ context.Context, _, _, _ string, limit int) ([]Project, error) {
	s.limits = append(s.limits, limit)
	return nil, nil
}
func (s *limitStore) Project(context.Context, string, string) (Project, bool, error) {
	return Project{}, true, nil
}
func (s *limitStore) Statuses(context.Context, string, string) ([]Status, error) { return nil, nil }
func (s *limitStore) Types(context.Context, string, string) ([]IssueType, error) { return nil, nil }
func (s *limitStore) Labels(context.Context, string, string) ([]Label, error)    { return nil, nil }
func (s *limitStore) ProjectMembers(context.Context, string, string, string) ([]Member, error) {
	return nil, nil
}
func (s *limitStore) DeactivatedMembers(context.Context, string, string, string) ([]Member, error) {
	return nil, nil
}
func (s *limitStore) AttributeDefs(context.Context, string) ([]AttributeDef, error) { return nil, nil }
func (s *limitStore) Issues(_ context.Context, _, _ string, _ IssueFilter, limit int) ([]Issue, []any, error) {
	s.limits = append(s.limits, limit)
	return nil, nil, nil
}

func TestLimitIsCapped(t *testing.T) {
	s := &limitStore{}
	r := NewReader(s)
	a := access.RootActor(uuid.NewV7().String())
	id := uuid.NewV7().String()
	if _, ok, err := r.Projects(context.Background(), a, id, id, "", MaxPageSize*10); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, ok, err := r.Issues(context.Background(), a, id, id, ListQuery{}, "", MaxPageSize+1); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, _, err := r.Issues(context.Background(), a, id, id, ListQuery{}, "", 0); err != nil {
		t.Fatal(err)
	}
	// One more than the page, to tell whether a next page exists.
	want := []int{MaxPageSize + 1, MaxPageSize + 1, DefaultPageSize + 1}
	for i, l := range s.limits {
		if l != want[i] {
			t.Fatalf("limits = %v, want %v", s.limits, want)
		}
	}
}

// TestApplyingSkipsTrashedWorkspaces: a trashed workspace's attributes apply
// to no live project, so they don't count toward the cap.
func TestApplyingSkipsTrashedWorkspaces(t *testing.T) {
	defs := []AttributeDef{{Level: LevelOrg}, {Level: LevelWorkspace, ScopeID: "a"}}
	for range 5 {
		defs = append(defs, AttributeDef{Level: LevelWorkspace, ScopeID: "gone", ScopeTrashed: true})
	}
	if n := applying(defs, LevelOrg, ""); n != 2 {
		t.Fatalf("org level counts %d, want 2", n)
	}
	if n := applying(defs, LevelWorkspace, "a"); n != 2 {
		t.Fatalf("workspace level counts %d, want 2", n)
	}
}
