package main

import (
	"fmt"
	"io"

	"github.com/NucleusBaseDev/nucleus/tools/apitypes"
)

// cmdAPITypes writes the web app's API types from the Go structs, or with
// --check (make lint, dev check) fails when they are out of date.
func cmdAPITypes(args []string, out io.Writer) error {
	fs := newFlags("api-types", "api-types [--check]", out)
	check := fs.Bool("check", false, "change nothing; fail when "+apitypes.File+" is out of date")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return apiTypes(root, *check, out)
}

func apiTypes(root string, check bool, out io.Writer) error {
	if check {
		if err := apitypes.Check(root); err != nil {
			return err
		}
		fmt.Fprintf(out, "api types: %s is up to date\n", apitypes.File)
		return nil
	}
	changed, err := apitypes.Update(root)
	if err != nil {
		return err
	}
	state := "already up to date"
	if changed {
		state = "written"
	}
	fmt.Fprintf(out, "api types: %s %s\n", apitypes.File, state)
	return nil
}
