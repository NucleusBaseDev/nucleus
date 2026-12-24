package issues_test

import (
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func names[T any](list []T, name func(T) string) []string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = name(x)
	}
	return out
}

func statusNames(l issues.IssueList) []string {
	return names(l.Statuses, func(s issues.Status) string { return s.Name })
}

func (e *env) result(name string, payload map[string]any) issues.ProjectResult {
	e.t.Helper()
	var p issues.ProjectResult
	if err := json.Unmarshal(e.must(name, payload), &p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

// FR-44: statuses are added, renamed, reordered and deleted; a
// status in use, the last done status and duplicates are refused.
func TestStatusCatalog(t *testing.T) {
	e := newEnv(t)
	p := e.project("Flow", "FLW")
	sid := id()
	res := e.result(issues.CmdCreateStatus, map[string]any{"projectId": p.ID, "statusId": sid, "name": "Deployed", "category": "done"})
	if got := names(res.Statuses, func(s issues.Status) string { return s.Name }); len(got) != 6 || got[5] != "Deployed" {
		t.Fatalf("statuses = %v", got)
	}
	// A repeat with the id returns the project unchanged.
	e.must(issues.CmdCreateStatus, map[string]any{"projectId": p.ID, "statusId": sid, "name": "Deployed", "category": "done"})
	_, err := e.dispatch(issues.CmdCreateStatus, map[string]any{"projectId": p.ID, "statusId": id(), "name": "deployed", "category": "done"})
	_ = reason(t, err, pipeline.CodeValidation, "name_taken")
	_, err = e.dispatch(issues.CmdCreateStatus, map[string]any{"projectId": p.ID, "statusId": id(), "name": "Odd", "category": "cancelled"})
	_ = reason(t, err, pipeline.CodeValidation, "category")

	e.must(issues.CmdRenameStatus, map[string]any{"projectId": p.ID, "statusId": sid, "name": "Shipped"})
	_, err = e.dispatch(issues.CmdRenameStatus, map[string]any{"projectId": p.ID, "statusId": sid, "name": "done"})
	_ = reason(t, err, pipeline.CodeValidation, "name_taken")

	l := e.list(p.ID)
	ids := names(l.Statuses, func(s issues.Status) string { return s.ID })
	ids[0], ids[5] = ids[5], ids[0]
	e.must(issues.CmdReorderStatuses, map[string]any{"projectId": p.ID, "statusIds": ids})
	if got := statusNames(e.list(p.ID)); got[0] != "Shipped" || got[5] != "Backlog" {
		t.Fatalf("reordered = %v", got)
	}
	_, err = e.dispatch(issues.CmdReorderStatuses, map[string]any{"projectId": p.ID, "statusIds": ids[1:]})
	_ = reason(t, err, pipeline.CodeValidation, "order")

	// A status in use is refused with the count; Done stays while it is the
	// last done status once Shipped is gone.
	i := e.issue(p.ID, "Ship it")
	e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": sid})
	_, err = e.dispatch(issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": sid})
	if pe := reason(t, err, pipeline.CodeConflict, "in_use"); pe.Details["issues"] != float64(1) && pe.Details["issues"] != 1 {
		t.Fatalf("details = %v", pe.Details)
	}
	e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "status": "Todo"})
	e.must(issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": sid})
	var done string
	for _, s := range e.list(p.ID).Statuses {
		if s.Category == issues.CategoryDone {
			done = s.ID
		}
	}
	_, err = e.dispatch(issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": done})
	_ = reason(t, err, pipeline.CodeConflict, "last_done")
	if got := statusNames(e.list(p.ID)); len(got) != 5 {
		t.Fatalf("after delete = %v", got)
	}
}

// FR-45: types follow the statuses' rules; labels take one of
// eight colours and come back with the project's list.
func TestTypesAndLabels(t *testing.T) {
	e := newEnv(t)
	p := e.project("Kinds", "KND")
	tid := id()
	e.must(issues.CmdCreateType, map[string]any{"projectId": p.ID, "typeId": tid, "name": "Chore"})
	i := e.issue(p.ID, "Sweep")
	e.must(issues.CmdSetType, map[string]any{"issueId": i.ID, "typeId": tid})
	_, err := e.dispatch(issues.CmdDeleteType, map[string]any{"projectId": p.ID, "typeId": tid})
	_ = reason(t, err, pipeline.CodeConflict, "in_use")
	e.must(issues.CmdRenameType, map[string]any{"projectId": p.ID, "typeId": tid, "name": "Housekeeping"})

	lid := id()
	_, err = e.dispatch(issues.CmdCreateLabel, map[string]any{"projectId": p.ID, "labelId": lid, "name": "ux", "color": "teal"})
	_ = reason(t, err, pipeline.CodeValidation, "color")
	e.must(issues.CmdCreateLabel, map[string]any{"projectId": p.ID, "labelId": lid, "name": "ux", "color": "violet"})
	e.must(issues.CmdCreateLabel, map[string]any{"projectId": p.ID, "labelId": id(), "name": "Backend", "color": "sky"})
	_, err = e.dispatch(issues.CmdCreateLabel, map[string]any{"projectId": p.ID, "labelId": id(), "name": "UX", "color": "red"})
	_ = reason(t, err, pipeline.CodeValidation, "name_taken")
	e.must(issues.CmdRenameLabel, map[string]any{"projectId": p.ID, "labelId": lid, "name": "Design"})
	l := e.list(p.ID)
	if got := names(l.Labels, func(x issues.Label) string { return x.Name + ":" + x.Color }); len(got) != 2 || got[0] != "Backend:sky" || got[1] != "Design:violet" {
		t.Fatalf("labels = %v", got)
	}
	e.must(issues.CmdDeleteLabel, map[string]any{"projectId": p.ID, "labelId": lid})
	if l := e.list(p.ID); len(l.Labels) != 1 {
		t.Fatalf("labels after delete = %v", l.Labels)
	}
	// Catalog commands are for the project's admins.
	for _, name := range []string{issues.CmdCreateStatus, issues.CmdDeleteType, issues.CmdCreateLabel, issues.CmdReorderTypes} {
		if r, ok := pipeline.Lookup(name); !ok || r.MinRole != access.RoleAdmin {
			t.Errorf("%s = %+v", name, r)
		}
	}
}
