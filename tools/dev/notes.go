package main

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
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
	seen := map[string]bool{}
	var keys []string
	commits := 0
	for _, subject := range strings.Split(log, "\n") {
		if strings.TrimSpace(subject) == "" {
			continue
		}
		commits++
		m := subjectKeys.FindStringSubmatch(strings.TrimSpace(subject))
		if m == nil {
			continue
		}
		for _, k := range strings.Split(m[1], ",") {
			k = strings.TrimSpace(k)
			project, _, _ := strings.Cut(k, "-")
			if slices.Contains(projects, project) && !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	return keys, commits
}
