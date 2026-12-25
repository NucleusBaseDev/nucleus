// Command dev is the Nucleus development tool (AIO-2): one cross-platform
// program that every agent and person runs the same way, on macOS, Linux and
// Windows, through scripts/dev.sh or scripts/dev.ps1.
//
// Its output is short on purpose: one line per step, and only the tail of a
// failure, with the full log in test-results/dev/. Exit codes: 0 success,
// 1 failure (for dev ship: a gate failed, the commit is kept, nothing pushed),
// 2 bad usage, 3 stopped before changing anything (a rebase conflict, a dirty
// tree, a bad commit message), 4 CI failed on the pushed commit, 5 a CI job
// still stuck after its one rerun.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

const usage = `usage: dev <command> [flags]

commands:
  check          run the gates the change needs that have not passed on this code: lint, unit, build, e2e (--all, --only, --skip, --no-wait, -v)
  e2e            run some browser tests: e2e [--project P,Q ...] [--repeat N] [--failed] [spec[:line] ...]; --at <ref> runs them on another commit in a temporary worktree
  quarantine     check the entries of .flaky-quarantine.txt; --report FILE --exit N judges a Playwright JSON report by them (make e2e, CI)
  log            list the last run's failures of a gate, or print one: log <gate> [--failure N] [--at]
  ci             report the CI run for HEAD and its failing tests (--wait, --rerun-failed); ci log [--run ID] [--failure N]; ci trace --failure N [--run ID]; ci history <spec[:line] | title> [--branch main] [--runs 10]
  shots          take design-pass screenshots (--screens, --themes, --viewports)
  ship           [-m MSG [--exclude PATH ...]] rebase on origin/main, check (gates that passed on this code are reused), push to main (--pr: open a PR), wait for CI with -m or --wait; exit 1 gate failed, 3 stopped, 4 CI failed, 5 CI job stuck
  update         fetch and rebase the current branch on origin/main, nothing pushed; a conflict is aborted and listed (exit 3)
  merge          rebase-merge an approved PR when its CI is green and it contains origin/main (else exit 3: dev ship --pr again): merge <n>
  worktree       worktree new <branch> [--dir]: a worktree on a new branch from origin/main; worktree list: each one's state, PR and merged; worktree done [<branch>]: remove a merged one and its branches (else exit 3)
  parallel       report whether another agent holds a claim (--me, --claims), and the gate runs in progress on this machine
  deploy         deploy a green origin/main commit: plan, clean build, backup, upload, health check, rollback, release notes (--ref, --no-ci, --force, --plan, --issues)
  backup         take an online backup of production into the backup folder
  release-notes  list the issue keys in a commit range: release-notes <from>..<to>
  changes        say which gates the commits since --base need (docs, devtool or all) and, with --reuse, whether the pull request's run tested this code; for CI
  sync-skills    copy .agents/skills/nucleus-* and write .agents/agents roles to the agents' folders, turn off skills not in .agents/skills-on.txt (--check)
  api-types      write web/src/data/api.gen.ts, the web app's types for the API, from the Go structs (--check)
  licences       write web/public/third-party-licences.txt, the licences of the Go modules and npm packages in the binary, and fail on one that is unknown or not allowed (--check)
  private-details  fail on personal home paths and local production values in the repository's files
  go-lint        run golangci-lint and fail on what the change since origin/main is responsible for (every finding in the folders of .golangci-full.txt)
  coverage       run the Go and web tests with coverage and fail below the values in .coverage.json: coverage [go] [web]
  skill-page     render a nucleus-* skill and its role models as a KB HTML block
  whoami         print this agent's attribution line and claim text (--agent)

Run "dev <command> -h" for a command's flags.`

// errStopped is a refusal that changed nothing (exit 3).
var errStopped = errors.New("stopped")

// usageError is a bad command line (exit 2).
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(stdout, usage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	commands := map[string]func([]string, io.Writer) error{
		"check":           cmdCheck,
		"e2e":             cmdE2E,
		"log":             cmdLog,
		"ci":              cmdCI,
		"shots":           cmdShots,
		"ship":            cmdShip,
		"update":          cmdUpdate,
		"merge":           cmdMerge,
		"worktree":        cmdWorktree,
		"parallel":        cmdParallel,
		"deploy":          cmdDeploy,
		"backup":          cmdBackup,
		"release-notes":   cmdReleaseNotes,
		"sync-skills":     cmdSyncSkills,
		"api-types":       cmdAPITypes,
		"licences":        cmdLicences,
		"skill-page":      cmdSkillPage,
		"private-details": cmdPrivateDetails,
		"go-lint":         cmdGoLint,
		"coverage":        cmdCoverage,
		"changes":         cmdChanges,
		"quarantine":      cmdQuarantine,
		"whoami":          cmdWhoami,
	}
	fn, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "dev: unknown command %q\n\n%s\n", args[0], usage)
		return 2
	}
	return exitCode(args[0], fn(args[1:], stdout), stderr)
}

// exitCode prints err and gives the exit code for it (see the package comment).
func exitCode(cmd string, err error, stderr io.Writer) int {
	var ue usageError
	code := 1
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ue):
		fmt.Fprintf(stderr, "dev %s: %s\n", cmd, ue.msg)
		return 2
	case errors.Is(err, errStopped):
		code = 3
	case errors.Is(err, errCIFailed):
		code = 4
	case errors.Is(err, errCIStuck):
		code = 5
	}
	fmt.Fprintf(stderr, "dev %s: %v\n", cmd, err)
	return code
}
