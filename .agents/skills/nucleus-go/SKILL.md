---
name: nucleus-go
description: The Nucleus standard for Go code - function size, shared helpers, interfaces, errors, comments and lint, with an example handler to copy. Use before writing, changing or reviewing any Go file in cmd/, internal/ or tools/. For SQL, migrations or internal/store/sqlite also load nucleus-db; for tests, nucleus-test.
---

# Nucleus Go standard

Runs the same way on Claude Code and Codex (Cursor later). It applies to new
and changed code; old code moves over in its module's refactor, not in
passing. A rule marked *not enforced* has no automatic check yet: follow it
anyway.

## Keep

- The standard library's HTTP router, `database/sql` and hand-written SQL. No
  web framework, ORM or `sqlc`.
- The module diagram in `ARCHITECTURE-SPINE.md`. Enforced by
  `internal/archtest`.
- One command pipeline (`internal/pipeline`) for every write.

## Functions

- One function does one job, and its name says which. A command handler reads
  as steps: decode, validate, load, decide, write (*not enforced*).
- At most 100 lines and a cyclomatic complexity of 20, test functions
  included. Enforced by lint.
- One topic per file. Past about 600 lines, look for a second topic to move
  out. A guide, not a gate.

## Shared code (*not enforced*)

- Before writing a helper, search for one, starting in `internal/shared`. The
  same helper in a second package moves there.
- `internal/shared` holds small functions with no domain knowledge. It imports
  only `pipeline` and `doc` (this part is enforced by `internal/archtest`).
- A rule that belongs to one module stays there, even when two modules look
  alike today.

## Interfaces (*not enforced*)

- Define an interface where it is used, with only the methods that caller
  needs, and let a helper take that interface, not the module's whole port.
- `internal/issues` is the pattern. Each topic's file defines its own
  (`ParentPort` in `parent.go`, `CommentPort` in `comments.go`), and `Port`
  only joins them. For a new topic, don't extend `Port`: define the interface
  beside its commands, get it from the transaction as `rankPort` does in
  `rank.go`, and assert it in the store
  (`var _ issues.RankPort = issuesSQL{}`).

## Errors

- Return `pipeline.Errorf` codes to callers, or the constructors in
  `internal/shared` (`Invalid`, `Conflict`, `NotFound`).
- Wrap other errors with `%w` and say what was being done, in lower case:
  `fmt.Errorf("migration %s/%s: %w", kind, name, err)`.
- Compare with `errors.Is` and `errors.As`, never `==` or a type assertion.
  Enforced by lint.
- Log an error or return it, not both.
- Ignore an error only with a comment that says why it is safe. Lint catches
  the ignored error, not a missing comment after `_ =`.

## Response structs

- After changing a struct the web app reads, run `scripts/dev.sh api-types` and
  commit `web/src/data/api.gen.ts` with it. Enforced by lint. A field renamed
  or removed then fails the web type check where a screen still uses it.
- A new response struct, closed list of values or list that is never `null` is
  named in `tools/apitypes/config.go`, and its route or command in
  `internal/adapter/http/apitypes_test.go`, which checks real responses against
  the types.
- The generator refuses a type with its own `MarshalJSON`, since it can't tell
  what that writes.

## Comments (*not enforced*)

- Say why, in words that stand on their own. Don't restate the code.
- No issue keys: `git blame` leads to the commit and its key. `AD-NN`
  references stay where they name the rule the code follows.
- Every package has a package comment.

## Lint

- `scripts/dev.sh go-lint` runs the rules in `.golangci.yml`; `dev check` and
  CI run it too. New and changed code fails, and so does an old oversized
  function that grows. In the folders of `.golangci-full.txt`, everything
  fails.
- Already exempt: `fmt.Fprint*`, and a deferred `Close`, `Rollback` or
  `Remove`. A `Close` that isn't deferred is checked.
- When a rule looks wrong for the code, look in the code and `.golangci.yml`
  for an earlier answer, then ask the owner once. Record the answer with its
  reason: `//nolint:<rule> // <reason>` on the function, or `.golangci.yml`
  when it holds everywhere. A long `switch` that only dispatches is a fair
  reason; "legacy" isn't. Never add an exception unasked.

## Example to copy

`setDueDate` in `internal/issues/due_date.go`. Each step is a few lines, a
refusal names its reason, and an unchanged value writes nothing:

```go
func setDueDate(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetDueDate) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	date := strings.TrimSpace(c.DueDate)
	if date != "" && !ValidDate(date) {
		return nil, shared.Invalid("due_date", "dueDate %q is not a calendar date YYYY-MM-DD", c.DueDate)
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	if date == i.DueDate {
		return issueResult{i.ID}, nil
	}
	if err := p.SetDueDate(ctx, i.ID, date); err != nil {
		return nil, err
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}
```
