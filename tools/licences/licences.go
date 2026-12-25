// Package licences writes the licence notices of everything compiled into the
// Nucleus binary: Go, the Go modules and the npm packages. `dev licences` runs
// it, and `dev licences --check` fails when the file is out of date or when a
// dependency's licence isn't known or isn't allowed.
//
// A licence is recognised by its whole text, not by its name, so a changed
// condition isn't taken for the usual one. What may be used, and the recorded
// answers for packages with incomplete details, are in policy.go.
package licences

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// File is the generated file, from the repository root. Vite copies it into
// the web app, which the binary embeds.
const File = "web/public/third-party-licences.txt"

// Command is what brings File up to date.
const Command = "scripts/dev.sh licences"

const policyFile = "tools/licences/policy.go"

// ErrStale says the file on disk isn't what the dependencies give.
var ErrStale = errors.New("out of date")

type source string

const (
	golang source = "Go module"
	npm    source = "npm package"
)

// pkg is one dependency.
type pkg struct {
	Source        source
	Name, Version string
	Declared      string // what an npm package says its licence is
	Files         []file
	Licences      []string // what its files hold
	Notes         []string
}

func (p pkg) String() string { return fmt.Sprintf("%s %s %s", p.Source, p.Name, p.Version) }

// file is a licence or notice of a package. Name is its path in the package.
type file struct {
	Name, Text string
	inFolder   bool // it is in a folder that holds only licences
	skip       bool // its licence is one that Nucleus didn't choose
}

// isLicence says that a file must hold a licence, by its name: a notice may
// hold only names.
func (f file) isLicence() bool {
	return f.inFolder || licenceName.MatchString(path.Base(f.Name))
}

var (
	licenceName = regexp.MustCompile(`(?i)licen[cs]e|^copying|^(mit|apache|bsd|[al]?gpl|mpl|epl)([-_.]|$)`)
	// licenceFolder holds only licences, whatever its files are called.
	licenceFolder = regexp.MustCompile(`(?i)^licen[cs]es$`)
	noticeName    = regexp.MustCompile(`(?i)^(notice|patents|copyright|third.?party)`)
	// codeName are source files that only have such a name.
	codeName = regexp.MustCompile(`(?i)\.(go|s|h|c|[cm]?[jt]sx?|json|map|ya?ml)$`)
)

// licenceFiles reads the licences and notices in dir, by name, and everything
// in a LICENSES folder there.
func licenceFiles(dir, prefix string) ([]file, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []file
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() && licenceFolder.MatchString(n) {
			inside, err := folderFiles(filepath.Join(dir, n), prefix+n+"/")
			if err != nil {
				return nil, err
			}
			out = append(out, inside...)
		}
		if e.IsDir() || codeName.MatchString(n) || !licenceName.MatchString(n) && !noticeName.MatchString(n) {
			continue
		}
		f, err := readFile(filepath.Join(dir, n), prefix+n)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// folderFiles reads every file in a licence folder and the folders in it,
// except source files.
func folderFiles(dir, prefix string) ([]file, error) {
	var out []file
	err := filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || codeName.MatchString(d.Name()) {
			return err
		}
		rel, err := filepath.Rel(dir, at)
		if err != nil {
			return err
		}
		f, err := readFile(at, prefix+filepath.ToSlash(rel))
		f.inFolder = true
		out = append(out, f)
		return err
	})
	return out, err
}

func readFile(from, name string) (file, error) {
	raw, err := os.ReadFile(from)
	if err != nil {
		return file{}, err
	}
	if !utf8.Valid(raw) {
		return file{}, fmt.Errorf("%s is not UTF-8", from)
	}
	return file{Name: name, Text: clean(raw)}, nil
}

// clean gives the same text on every platform: LF line ends, no spaces before
// them, and no empty lines around it.
func clean(raw []byte) string {
	text := strings.TrimPrefix(string(raw), "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// sameCopy adds p to byID. Two copies of one version must have the same files.
func sameCopy(byID map[string]pkg, p pkg) error {
	if have, ok := byID[p.String()]; ok && (have.Declared != p.Declared || !slices.Equal(have.Files, p.Files)) {
		return fmt.Errorf("%s is installed twice with different licence files: %s", p, npmFix)
	}
	byID[p.String()] = p
	return nil
}

func sortedPackages(byID map[string]pkg) []pkg {
	out := make([]pkg, 0, len(byID))
	for _, p := range byID {
		slices.SortFunc(p.Files, func(a, b file) int { return strings.Compare(a.Name, b.Name) })
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b pkg) int { return strings.Compare(a.String(), b.String()) })
	return out
}

// Update writes File when it isn't up to date, and says whether it did.
func Update(root string) (bool, error) { return update(root, nucleusPolicy) }

func update(root string, pol policy) (bool, error) {
	want, err := generate(root, pol)
	if err != nil {
		return false, err
	}
	p := filepath.Join(root, filepath.FromSlash(File))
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
func Check(root string) error { return check(root, nucleusPolicy) }

func check(root string, pol policy) error {
	want, err := generate(root, pol)
	if err != nil {
		return err
	}
	have, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !bytes.Equal(have, want) {
		return fmt.Errorf("%s is %w: a dependency or its licence changed, or it was edited by hand; run %s", File, ErrStale, Command)
	}
	return nil
}

func generate(root string, pol policy) ([]byte, error) {
	own, err := ownFiles(root)
	if err != nil {
		return nil, err
	}
	modules, err := goModules(root)
	if err != nil {
		return nil, err
	}
	packages, err := npmPackages(root, pol.builders)
	if err != nil {
		return nil, err
	}
	j := &judge{policy: pol, used: map[string]bool{}}
	goLang := j.judge(goItself())
	for _, list := range [][]pkg{modules, packages} {
		for i := range list {
			list[i] = j.judge(list[i])
		}
	}
	j.unused()
	if len(j.problems) > 0 {
		return nil, fmt.Errorf("the licences of the dependencies have %d problem(s) (README, \"Dependency licences\"):\n- %s",
			len(j.problems), strings.Join(j.problems, "\n- "))
	}
	return render(own, append([]pkg{goLang}, modules...), packages), nil
}

// ownFiles are Nucleus's own licence and notice.
func ownFiles(root string) ([]file, error) {
	var out []file
	for _, name := range []string{"LICENSE", "NOTICE"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return nil, err
		}
		out = append(out, file{Name: name, Text: clean(raw)})
	}
	return out, nil
}
