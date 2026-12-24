// Package apitypes writes the web app's TypeScript types for the API's JSON
// from the Go structs the server encodes, so a field renamed or removed in Go
// breaks the web build. `dev api-types` runs it.
//
// It reads the structs' source with go/types instead of importing them: it
// needs their comments and the http adapter's unexported types, and the dev
// tool must build when the app doesn't. A type follows encoding/json as the
// server uses it: what may be left out is optional, and what may be null is
// `| null`. A slice or a map is null in Go until something is put in it, so
// one is nullable unless Config.NonNil names it; Checker tests that, and every
// other claim, on real responses.
package apitypes

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// File is the generated file, from the repository root.
const File = "web/src/data/api.gen.ts"

// Command is what brings File up to date.
const Command = "scripts/dev.sh api-types"

// ErrStale says the file on disk isn't what the Go structs give.
var ErrStale = errors.New("out of date")

// Update writes File, and reports whether it changed.
func Update(root string) (bool, error) { return update(root, API) }

func update(root string, c Config) (bool, error) {
	want, p, err := generate(root, c)
	if err != nil {
		return false, err
	}
	have, err := os.ReadFile(p)
	if err == nil && bytes.Equal(have, want) {
		return false, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, os.WriteFile(p, want, 0o644)
}

// Check fails with ErrStale when File isn't what Update would write.
func Check(root string) error { return check(root, API) }

func check(root string, c Config) error {
	want, p, err := generate(root, c)
	if err != nil {
		return err
	}
	have, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !bytes.Equal(have, want) {
		return fmt.Errorf("%s is %w: the Go structs changed, or it was edited by hand; run %s", File, ErrStale, Command)
	}
	return nil
}

func generate(root string, c Config) (text []byte, file string, err error) {
	s, err := Load(root, c)
	if err != nil {
		return nil, "", err
	}
	return s.TypeScript(), filepath.Join(root, filepath.FromSlash(File)), nil
}
