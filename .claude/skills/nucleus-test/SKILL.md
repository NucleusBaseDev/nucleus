---
name: nucleus-test
description: The Nucleus standard for tests - what to test, at which level (Go, Vitest, Playwright), in which browsers, and how to keep tests stable and fast, with an example to copy. Use before writing, changing or reviewing any test (*_test.go, *.test.ts, *.test.tsx, web/e2e). How to run the gates is in nucleus-fix.
---

# Nucleus test standard

Runs the same way on Claude Code and Codex (Cursor later). It applies to new
and changed tests; don't rewrite old ones in passing. A rule marked *not
enforced* has no automatic check yet: follow it anyway.

## What to test (*only coverage is enforced*)

- Test each behaviour, and don't let coverage drop. CI fails when Go (without
  the dev tool) or web drops below its value in `.coverage.json`;
  `scripts/dev.sh coverage [go] [web]` measures it here. Raise a value when the
  run says so; ask the owner before lowering one.
- Every bug fix has a test that fails without the fix. Check that it does.
- Test through the public surface: a command, a query, a rendered component. A
  refactor that keeps behaviour shouldn't need test changes.

## Which level

Use the lowest level that can catch the bug.

| Level | Use it for |
| --- | --- |
| Go unit | Domain rules, parsing, permissions |
| Go with a real SQLite file | Queries, migrations, constraints |
| Vitest | Hooks, the command queue, component states |
| A story | How a component in `ui` looks in each state, and its accessibility |
| Playwright | A user's flow across screens, layout, focus, real browser behaviour |

## Go tests

- Use the package's own set-up (`newEnv` in `internal/issues`): a real SQLite
  file in `t.TempDir()`, written through commands. No mocks of the store.
- For several inputs, loop over a table, and make a failure say which case
  broke: `t.Run` with a name, or the input in the message.
- The lint limits apply to test functions too. New lines that ignore what
  `code(…)` or `reason(…)` returns write `_ = code(…)`.
- Tests that share no state call `t.Parallel()` (*not enforced*; no test does
  yet). A test that replaces a package variable shares state.
- CI runs the Go tests with the race detector (`make race`). A test that
  measures time skips itself with `testing.Short()`: it fails under the
  detector's overhead.

## Stories

- A story is a test: `vitest run` opens each one in Chromium, in light and in
  dark, plays its `play` function, and checks its accessibility with axe. The
  other checks are in `web/.storybook/storyChecks.ts`: no logged error, no
  request the pretend server doesn't know, nothing from another site.
- Run them alone with `cd web && npx vitest run --project 'stories-*'`, or add
  a file name for one component's. `--project unit` leaves them out.
- They run with reduced motion, so a check never sees half an animation.
- Never turn a check off in a story. How to handle an accessibility problem is
  in `nucleus-web`.

## Browser tests

- Import `test` and `expect` from `web/e2e/test.ts`, which also fails a test on
  a Content-Security-Policy violation. Use its `activate()`, which taps on
  touch projects and clicks elsewhere.
- Set up data through the API (`web/e2e/kb-helpers.ts`), with unique names: the
  tests share one server. Use `isolatedOrg` when row order matters.
- Find elements by role, label or test id, or by a `data-*` or ARIA attribute
  for a state, never by class name. Unit tests too. Enforced by
  `web/src/classLookups.test.ts` in the unit tests, which names the file and
  line. `ALLOWED` there lists the few exceptions, each with its reason; an
  entry that is no longer needed fails too. Don't add one without the owner's
  agreement. An open menu or dialog hides the rest of the page from the role
  tree: use `includeHidden` to find something behind it.
- "a page is marked AI" in `web/e2e/tags.spec.ts` is a short one to copy.
- Every test runs in Chromium, as `desktop` and `phone-touch`. Firefox and
  WebKit run only tagged tests, `test('…', { tag: '@key-flow' }, async …)`:
  - `@key-flow` for the main flows: sign in; create and edit a page; create and
    edit an issue; move a card on the board; search. Don't add others without
    the owner's yes (*not enforced*).
  - `@firefox` or `@webkit` for a test of a bug in that browser, with a comment
    that says what the browser does. A test that was only slow there gets none.
- To run an untagged test in Firefox or WebKit, name it and the browser:
  `scripts/dev.sh e2e web/e2e/<spec>:<line> --project firefox`.
- A test that can't work in a project skips itself with `chromiumOnly()` or
  `skipIn()` from `test.ts`, giving the reason.

## Stability

- No fixed sleeps, such as `waitForTimeout` or `time.Sleep` (*not enforced*).
  Wait for the state the test needs: `await expect(…)`, or `expect.poll` for
  the server's.
- A test that passes only on retry is flaky and fails `dev check`, `dev ship`
  and CI, unless `.flaky-quarantine.txt` lists it with its issue. Quarantined
  tests still run and report, but fail nothing. An agent may add a test only
  when it is flaky on `main` too; `nucleus-fix` step 6 says how. That the issue
  is open is *not enforced*.

## Speed

- A full run that is needed may take as long as it takes. Don't repeat one that
  already passed: `dev check` reuses it. While you work, run only the tests
  near the change.

## Example to copy

`TestSetDueDate` in `internal/issues/attributes_test.go` tests the handler that
`nucleus-go` shows. It goes through the command, and checks what is stored,
each refusal by its reason, and clearing the value. Adapted here to the rules
above: a named subtest for each bad date, and `_ =`.

```go
func TestSetDueDate(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	got := decodeIssue(t, e.must(issues.CmdSetDueDate, map[string]any{"issueId": i.ID, "dueDate": "2028-02-29"}))
	if got.DueDate != "2028-02-29" {
		t.Fatalf("due = %+v", got)
	}
	for _, bad := range []string{"2026-02-30", "2027-02-29", "31/12/2026", "2026-12-31T00:00:00Z", "2026-1-5", "tomorrow"} {
		t.Run(bad, func(t *testing.T) {
			_, err := e.dispatch(issues.CmdSetDueDate, map[string]any{"issueId": i.ID, "dueDate": bad})
			_ = reason(t, err, pipeline.CodeValidation, "due_date")
		})
	}
	e.must(issues.CmdSetDueDate, map[string]any{"issueId": i.ID, "dueDate": ""})
	if v := e.byKey(i.Key); v.Issue.DueDate != "" {
		t.Fatalf("cleared = %+v", v.Issue)
	}
}
```
