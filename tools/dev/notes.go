package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// projects are the Nucleus issue projects. The dev tool never calls Nucleus,
// so a new project is added here (AIO-13).
var projects = []string{"BEN", "FEN", "AIO"}

// subjectKeys is the key list a commit subject starts with, as in
// "BEN-20, FEN-36: summary".
var subjectKeys = regexp.MustCompile(`^([A-Z][A-Z0-9]{1,9}-[0-9]+(?:\s*,\s*[A-Z][A-Z0-9]{1,9}-[0-9]+)*)\s*:`)

func cmdReleaseNotes(args []string, out io.Writer) error {
	fs := newFlags("release-notes", "release-notes <from>..<to>", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() != 1 || !strings.Contains(fs.Arg(0), "..") {
		return usageError{"want one commit range such as v1.2.0..HEAD or 89d48a8..bb603a0"}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	log, err := output(root, "git", "log", "--format=%s", fs.Arg(0))
	if err != nil {
		return err
	}
	keys, commits := issueKeys(log)
	fmt.Fprintf(out, "commits: %d\n", commits)
	for _, k := range keys {
		fmt.Fprintln(out, k)
	}
	return nil
}

// issueKeys reads one commit subject per line and returns the issue keys the
// subjects start with, in first-seen order without duplicates, and the
// number of commits. Keys in a body (an attribution line, a decision id) and
// keys outside the projects are not issues.
func issueKeys(log string) ([]string, int) {
	notes, count := parseIssues(log, false)
	var keys []string
	for _, issue := range notes {
		keys = append(keys, issue.key)
	}
	return keys, count
}

type releaseIssue struct {
	key, title, kind, shipped string
}

// The first commit for a key is when the change shipped. Deploy supplies
// oldest-first subjects prefixed by the committer date and a tab.
func parseIssues(log string, dated bool) ([]releaseIssue, int) {
	seen := map[string]bool{}
	var notes []releaseIssue
	commits := 0
	for _, subject := range strings.Split(log, "\n") {
		if strings.TrimSpace(subject) == "" {
			continue
		}
		commits++
		date := ""
		if dated {
			date, subject, _ = strings.Cut(subject, "\t")
		}
		subject = strings.TrimSpace(subject)
		m := subjectKeys.FindStringSubmatch(subject)
		if m == nil {
			continue
		}
		for _, k := range strings.Split(m[1], ",") {
			k = strings.TrimSpace(k)
			project, _, _ := strings.Cut(k, "-")
			if slices.Contains(projects, project) && !seen[k] {
				seen[k] = true
				title := strings.TrimSpace(subject[len(m[0]):])
				notes = append(notes, releaseIssue{key: k, title: title, shipped: date})
			}
		}
	}
	return notes, commits
}

// readIssueDetails accepts one JSON value so an interactive caller can
// answer the plan without closing stdin. A file can include other issues.
func readIssueDetails(path string, issues []releaseIssue, input io.Reader, out io.Writer) error {
	if path == "-" {
		fmt.Fprintln(out, "==> enter issues as a JSON array (key, title, type)")
	} else {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		input = f
	}
	var rows []struct{ Key, Title, Type string }
	if err := json.NewDecoder(input).Decode(&rows); err != nil {
		return fmt.Errorf("expected an array of issues with key, title and type: %w", err)
	}
	byKey := make(map[string]releaseIssue)
	for _, row := range rows {
		byKey[row.Key] = releaseIssue{title: strings.TrimSpace(row.Title), kind: row.Type}
	}
	for i, issue := range issues {
		row := byKey[issue.key]
		if row.title == "" || !slices.Contains([]string{"Feature", "Bug", "Task"}, row.kind) {
			fmt.Fprintf(out, "warning: no usable issue metadata for %s; using commit summary\n", issue.key)
			continue
		}
		issues[i].title, issues[i].kind = row.title, row.kind
	}
	return nil
}

func (issue releaseIssue) group() string {
	if strings.HasPrefix(issue.key, "AIO-") {
		return "Process (AIO)"
	}
	switch issue.kind {
	case "Feature":
		return "Features"
	case "Bug":
		return "Fixes"
	case "":
		// Standalone deploys have only the shared commit summary.
		verb, _, _ := strings.Cut(strings.ToLower(issue.title), " ")
		switch verb {
		case "fix", "repair", "correct":
			return "Fixes"
		case "add", "introduce", "support":
			return "Features"
		}
	}
	return "Tasks"
}

// Keep titles literal, including titles with Markdown syntax or a second key.
var escapeTitle = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "`", "\\`", "<", "&lt;", ">", "&gt;", "\n", " ", "\r", " ")

func writeReleasePage(out io.Writer, plan deployPlan, version, backup string, now time.Time) {
	previous := plan.previous
	if previous == "" {
		previous = "none"
	} else if !versionName.MatchString(previous) {
		previous = "unknown"
	}
	fmt.Fprintln(out, "==> release notes (Markdown)")
	fmt.Fprintf(out, "- Version: `%s`\n- Previous version: `%s`\n- Date: %s\n- Backup set: `%s`\n- CI run: %s\n- Health check: HTTPS `/healthz` passed with a valid certificate.\n", version, previous, now.Format(time.DateOnly), backup, plan.ciRun)
	for _, group := range []string{"Features", "Fixes", "Tasks", "Process (AIO)"} {
		first := true
		for _, issue := range plan.issues {
			if issue.group() != group {
				continue
			}
			if first {
				fmt.Fprintf(out, "\n## %s\n\n", group)
				first = false
			}
			fmt.Fprintf(out, "- [%s] %s", issue.key, escapeTitle.Replace(issue.title))
			if group == "Process (AIO)" {
				fmt.Fprintf(out, " (shipped %s)", issue.shipped)
			}
			fmt.Fprintln(out)
		}
	}
}
