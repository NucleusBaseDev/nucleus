package main

import (
	"flag"
	"fmt"
	"io"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
)

// licenceText is where the command gets the notices (replaced in tests: the
// web app may not be built there).
var licenceText = httpadapter.Licences

// licences runs `nucleus licences`: it prints Nucleus's licence and the
// licences and notices of the software compiled into the binary.
func licences(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("licences", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("licences: unexpected arguments %q", fs.Args())
	}
	text, err := licenceText()
	if err != nil {
		return fmt.Errorf("licences: %w", err)
	}
	_, err = stdout.Write(text)
	return err
}
