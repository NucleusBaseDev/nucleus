package main

import (
	"fmt"
	"io"
	"regexp"
	"strings"
)

// issueKey is a Nucleus issue key: a project key of 2 to 10 capitals and
// digits, a dash and a number, as in BEN-20 or AIO-2.
var issueKey = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-[0-9]+\b`)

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
	// %x00 ends each commit, so a body line can't be mistaken for a subject.
	log, err := output(root, "git", "log", "--format=%h %s%n%b%x00", fs.Arg(0))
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

// issueKeys returns the keys in the log in first-seen order, without
// duplicates, and the number of commits.
func issueKeys(log string) ([]string, int) {
	seen := map[string]bool{}
	var keys []string
	commits := 0
	for _, c := range strings.Split(log, "\x00") {
		if strings.TrimSpace(c) == "" {
			continue
		}
		commits++
		for _, k := range issueKey.FindAllString(c, -1) {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	return keys, commits
}
