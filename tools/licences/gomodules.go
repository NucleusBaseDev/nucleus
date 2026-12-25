package licences

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// platforms are the ones Nucleus is built for. A module can be compiled in on
// only some of them, and the file must be the same wherever it is written, so
// it lists the modules of all.
var platforms = []string{
	"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64",
}

// mainPackage is the released binary.
const mainPackage = "./cmd/nucleus"

type listedPackage struct {
	Dir    string
	Module *struct {
		Path, Version, Dir string
		Main               bool
	}
}

// goModules are the modules compiled into the binary on any platform. Their
// files are the ones in the folder of a compiled package or in a folder above
// it, up to the module's: a licence deeper down covers code that isn't used.
func goModules(root string) ([]pkg, error) {
	byID := map[string]pkg{}
	seen := map[string]bool{}
	for _, platform := range platforms {
		listed, err := goList(root, platform)
		if err != nil {
			return nil, err
		}
		for _, l := range listed {
			// The standard library has no module: goItself covers it.
			if l.Module == nil || l.Module.Main {
				continue
			}
			p := pkg{Source: golang, Name: l.Module.Path, Version: l.Module.Version}
			if l.Module.Dir == "" {
				return nil, fmt.Errorf("%s is not downloaded: run go mod download", p)
			}
			if err := addFolders(byID, seen, p, l.Module.Dir, l.Dir); err != nil {
				return nil, err
			}
		}
	}
	return sortedPackages(byID), nil
}

// addFolders adds to p in byID the licence files of dir and of the folders
// above it, up to moduleDir.
func addFolders(byID map[string]pkg, seen map[string]bool, p pkg, moduleDir, dir string) error {
	rel, err := filepath.Rel(moduleDir, dir)
	if err != nil {
		return err
	}
	if have, ok := byID[p.String()]; ok {
		p = have
	}
	for rel = filepath.ToSlash(rel); ; {
		if key := p.String() + " " + rel; !seen[key] {
			seen[key] = true
			prefix := rel + "/"
			if rel == "." {
				prefix = ""
			}
			files, err := licenceFiles(filepath.Join(moduleDir, filepath.FromSlash(rel)), prefix)
			if err != nil {
				return err
			}
			p.Files = append(p.Files, files...)
		}
		if rel == "." {
			break
		}
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			rel = rel[:i]
		} else {
			rel = "."
		}
	}
	byID[p.String()] = p
	return nil
}

// goList lists every package compiled into the binary for a platform. It sets
// what else the answer depends on, so that a setting of this machine doesn't
// change it. An empty GOFLAGS wouldn't do: Go then reads the one of go env -w.
func goList(root, platform string) ([]listedPackage, error) {
	goos, goarch, _ := strings.Cut(platform, "/")
	cmd := exec.Command("go", "list", "-deps", "-json=Dir,Module", mainPackage)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0", "GOFLAGS=-mod=readonly", "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list for %s: %w\n%s", platform, err, strings.TrimSpace(stderr.String()))
	}
	var listed []listedPackage
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var l listedPackage
		if err := dec.Decode(&l); errors.Is(err, io.EOF) {
			return listed, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list for %s: %w", platform, err)
		}
		listed = append(listed, l)
	}
}
