package main

import (
	"fmt"
	"io"

	"github.com/NucleusBaseDev/nucleus/tools/licences"
)

// cmdLicences writes the licence notices of what is in the binary, or with
// --check (make lint, dev check) fails when they are out of date. Both fail on
// a dependency whose licence is unknown or not allowed.
func cmdLicences(args []string, out io.Writer) error {
	fs := newFlags("licences", "licences [--check]", out)
	check := fs.Bool("check", false, "change nothing; fail when "+licences.File+" is out of date")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return licenceNotices(root, *check, out)
}

func licenceNotices(root string, check bool, out io.Writer) error {
	if check {
		if err := licences.Check(root); err != nil {
			return err
		}
		fmt.Fprintf(out, "licences: %s is up to date\n", licences.File)
		return nil
	}
	changed, err := licences.Update(root)
	if err != nil {
		return err
	}
	state := "already up to date"
	if changed {
		state = "written"
	}
	fmt.Fprintf(out, "licences: %s %s\n", licences.File, state)
	return nil
}
