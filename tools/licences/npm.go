package licences

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	lockFile = "web/package-lock.json"
	npmFix   = "run npm ci in web/"
)

type lockEntry struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	License string `json:"license"`
	Dev     bool   `json:"dev"`
	Link    bool   `json:"link"`
}

// npmPackages are the packages of the lock file that aren't only for
// development, and the builders, with the texts of the installed copies. One
// that is installed twice at the same version is listed once.
func npmPackages(root string, builders []builder) ([]pkg, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(lockFile)))
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages map[string]lockEntry `json:"packages"`
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		return nil, fmt.Errorf("%s: %w", lockFile, err)
	}
	byID := map[string]pkg{}
	for key, e := range lock.Packages {
		built := slices.IndexFunc(builders, func(b builder) bool { return key == "node_modules/"+b.Name })
		if key == "" || e.Link || e.Dev && built < 0 {
			continue
		}
		p := pkg{Source: npm, Name: e.Name, Version: e.Version, Declared: e.License}
		if p.Name == "" {
			p.Name = key[strings.LastIndex(key, "node_modules/")+len("node_modules/"):]
		}
		dir := filepath.Join(root, "web", filepath.FromSlash(key))
		if err := installed(dir, p); err != nil {
			return nil, err
		}
		if e.Dev {
			err = p.build(dir, builders[built])
		} else {
			p.Files, err = allLicenceFiles(dir)
		}
		if err != nil {
			return nil, err
		}
		if err := sameCopy(byID, p); err != nil {
			return nil, err
		}
	}
	for _, b := range builders {
		if _, ok := lock.Packages["node_modules/"+b.Name]; !ok {
			return nil, fmt.Errorf("%s: it has no %s: correct builders in %s", lockFile, b.Name, policyFile)
		}
	}
	return sortedPackages(byID), nil
}

// build gives p the part of its licence that is about what b writes.
func (p *pkg) build(dir string, b builder) error {
	f, err := readFile(filepath.Join(dir, b.File), b.File)
	if err != nil {
		return err
	}
	if b.Until != "" {
		own, _, found := strings.Cut(f.Text, b.Until)
		if !found {
			return fmt.Errorf("%s: %s has no %q: correct it in builders in %s", p, b.File, b.Until, policyFile)
		}
		f.Text = clean([]byte(own))
	}
	p.Files, p.Notes = []file{f}, []string{b.Note}
	return nil
}

// allLicenceFiles reads the licences and notices in a package's folder and the
// folders in it: any of its files can be in the web app. The packages inside
// its own node_modules have entries of their own.
func allLicenceFiles(dir string) ([]file, error) {
	var out []file
	err := filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		if at != dir && (d.Name() == "node_modules" || licenceFolder.MatchString(d.Name())) {
			return filepath.SkipDir // licenceFiles has read a licence folder already
		}
		rel, err := filepath.Rel(dir, at)
		if err != nil {
			return err
		}
		prefix := ""
		if rel != "." {
			prefix = filepath.ToSlash(rel) + "/"
		}
		files, err := licenceFiles(at, prefix)
		out = append(out, files...)
		return err
	})
	return out, err
}

// installed fails unless dir holds the version that the lock file names.
func installed(dir string, p pkg) error {
	raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is not installed: %s", p, npmFix)
	}
	if err != nil {
		return err
	}
	var have struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &have); err != nil {
		return fmt.Errorf("%s: package.json: %w", p, err)
	}
	if have.Version != p.Version {
		return fmt.Errorf("%s: version %s is installed: %s", p, have.Version, npmFix)
	}
	return nil
}
