package issues_test

import (
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// waiting names the project's statuses that wait for a person.
func (e *env) waiting(projectID string) (names []string) {
	e.t.Helper()
	for _, s := range e.list(projectID).Statuses {
		if s.WaitsForPerson {
			names = append(names, s.Name)
		}
	}
	return names
}

func TestSetStatusWaits(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	if got := e.waiting(p.ID); got != nil {
		t.Fatalf("a new project waits in %v", got)
	}
	byName := map[string]string{}
	for _, s := range p.Statuses {
		byName[s.Name] = s.ID
	}
	set := func(status string, on bool) issues.ProjectResult {
		var res issues.ProjectResult
		if err := json.Unmarshal(e.must(issues.CmdSetStatusWaits, map[string]any{"projectId": p.ID, "statusId": status, "waitsForPerson": on}), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	on := set(byName["In progress"], true)
	if got := e.waiting(p.ID); len(got) != 1 || got[0] != "In progress" || on.Revision <= p.Revision {
		t.Fatalf("waits in %v, revision %d", got, on.Revision)
	}
	if again := set(byName["In progress"], true); again.Revision != on.Revision {
		t.Fatalf("setting it again wrote: revision %d after %d", again.Revision, on.Revision)
	}
	// Other changes to the statuses keep it, and another project has none.
	e.must(issues.CmdRenameStatus, map[string]any{"projectId": p.ID, "statusId": byName["In progress"], "name": "Checking"})
	if got := e.waiting(p.ID); len(got) != 1 || got[0] != "Checking" {
		t.Fatalf("after a rename: %v", got)
	}
	if got := e.waiting(e.project("Second", "SEC").ID); got != nil {
		t.Fatalf("a second project waits in %v", got)
	}
	set(byName["In progress"], false)
	if got := e.waiting(p.ID); got != nil {
		t.Fatalf("turned off, waits in %v", got)
	}

	_, err := e.dispatch(issues.CmdSetStatusWaits, map[string]any{"projectId": p.ID, "statusId": byName["Done"], "waitsForPerson": true})
	_ = reason(t, err, pipeline.CodeValidation, "done")
	_, err = e.dispatch(issues.CmdSetStatusWaits, map[string]any{"projectId": p.ID, "statusId": byName["Todo"]})
	_ = reason(t, err, pipeline.CodeValidation, "waits_for_person")
	_, err = e.dispatch(issues.CmdSetStatusWaits, map[string]any{"projectId": p.ID, "statusId": id(), "waitsForPerson": true})
	_ = code(t, err, pipeline.CodeNotFound)
	editor := e.actorFor(e.user("ana", "project", p.ID), access.KindUser, "")
	_, err = e.dispatchAs(id(), issues.CmdSetStatusWaits, map[string]any{"projectId": p.ID, "statusId": byName["Todo"], "waitsForPerson": true}, editor)
	_ = code(t, err, pipeline.CodeForbidden)
}
