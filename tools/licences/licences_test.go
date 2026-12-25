package licences

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const gpl = "GNU General Public License\nVersion 3, 29 June 2007\n"

// fillers are what stands in the gaps of the known texts.
var fillers = strings.NewReplacer("<<1>>", "", "<<3>>", "THE AUTHOR", "<<4>>", "", "<<8>>", "THE OWNER", "<<10>>", "name of A")

// full is the text of a known licence, for one holder.
func full(t *testing.T, name, holder string) string {
	t.Helper()
	raw, err := textFiles.ReadFile("texts/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	return "Copyright (c) 2001 " + holder + "\n\n" + fillers.Replace(string(raw))
}

// repo is a small repository with one Go module for every platform, one for
// Windows only, and one npm package. Nothing is downloaded: the modules are
// folders in it.
type repo map[string]string

func newRepo(t *testing.T) repo {
	mit := full(t, "MIT", "The Dep Authors")
	return repo{
		"LICENSE": "Apache License", "NOTICE": "Nucleus\nCopyright 2026",
		"go.mod": "module example.com/app\n\ngo 1.21\n\n" +
			"require (\n\texample.com/dep v1.0.0\n\texample.com/win v1.2.0\n)\n\n" +
			"replace (\n\texample.com/dep => ./dep\n\texample.com/win => ./win\n)\n",
		"cmd/nucleus/main.go":         "package main\n\nimport _ \"example.com/dep/used\"\n\nfunc main() {}\n",
		"cmd/nucleus/main_windows.go": "package main\n\nimport _ \"example.com/win\"\n",
		"dep/go.mod":                  "module example.com/dep\n\ngo 1.21\n",
		"dep/LICENSE":                 mit,
		"dep/NOTICE.txt":              "Dep\r\nCopyright Dep Inc.  \r\n",
		"dep/used/used.go":            "package used\n",
		"dep/used/LICENSE":            full(t, "BSD-3-Clause", "The Used Authors"),
		"dep/unused/unused.go":        "package unused\n",
		"dep/unused/LICENSE":          gpl,
		"win/go.mod":                  "module example.com/win\n\ngo 1.21\n",
		"win/win.go":                  "package win\n",
		"win/LICENSE":                 mit,
		"web/public/keep":             "",
	}
}

type npmPackage struct {
	version, licence, text string
	dev                    bool
	more                   map[string]string // more files, by path
}

// npm adds a lock file with packages and installs them.
func (r repo) npm(t *testing.T, packages map[string]npmPackage) repo {
	t.Helper()
	r = maps.Clone(r)
	lock := map[string]lockEntry{"": {Name: "app"}}
	for name, p := range packages {
		dir := "node_modules/" + name
		lock[dir] = lockEntry{Version: p.version, License: p.licence, Dev: p.dev}
		if p.dev {
			continue // not installed: it must not be looked for
		}
		for n, text := range p.more {
			r["web/"+dir+"/"+n] = text
		}
		r["web/"+dir+"/package.json"] = `{"version": "` + p.version + `"}`
		if p.text != "" {
			r["web/"+dir+"/LICENSE"] = p.text
		}
	}
	raw, err := json.Marshal(map[string]any{"packages": lock})
	if err != nil {
		t.Fatal(err)
	}
	r[lockFile] = string(raw)
	return r
}

func (r repo) write(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range r {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// testPolicy is the real list of licences, without the answers that are about
// real packages.
var testPolicy = policy{allowed: nucleusPolicy.allowed, only: nucleusPolicy.only}

func TestUpdateAndCheck(t *testing.T) {
	r := newRepo(t).npm(t, map[string]npmPackage{
		// Code in a licence folder is no licence.
		"@scope/left": {version: "1.0.0", licence: "ISC", text: full(t, "ISC", "Left"), more: map[string]string{"licenses/spdx/parse.js": "export {}"}},
		"tool":        {version: "9.0.0", licence: "GPL-3.0", dev: true},
	})
	root := r.write(t)
	if err := check(root, testPolicy); !errors.Is(err, ErrStale) {
		t.Fatalf("check without the file = %v", err)
	}
	if changed, err := update(root, testPolicy); err != nil || !changed {
		t.Fatalf("update = %v, %v", changed, err)
	}
	if err := check(root, testPolicy); err != nil {
		t.Fatalf("check after update = %v", err)
	}
	if changed, err := update(root, testPolicy); err != nil || changed {
		t.Fatalf("second update = %v, %v", changed, err)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		"std (the Go standard library and runtime, https://go.dev)\n  BSD-3-Clause [3] [4]\n",
		"example.com/dep v1.0.0\n  BSD-3-Clause, MIT [5] [6] [7]\n",
		"example.com/win v1.2.0\n  MIT [5]\n", // the same text as dep's, compiled in on Windows only
		"@scope/left 1.0.0\n  ISC [8]\n",
		"  example.com/dep v1.0.0: LICENSE\n  example.com/win v1.2.0: LICENSE\n",
		"\nDep\nCopyright Dep Inc.\n",
		"Copyright (c) 2001 The Used Authors", "Copyright (c) 2001 Left",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the file lacks %q", want)
		}
	}
	for _, not := range []string{"\r", root, "tool", gpl} {
		if strings.Contains(text, not) {
			t.Errorf("the file holds %q", not)
		}
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(File)), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := check(root, testPolicy); !errors.Is(err, ErrStale) || !strings.Contains(err.Error(), Command) {
		t.Errorf("check after an edit = %v", err)
	}
}

func TestProblems(t *testing.T) {
	mit, epl := full(t, "MIT", "A"), full(t, "EPL-2.0", "A")
	for name, tc := range map[string]struct {
		pkg  npmPackage
		want string
	}{
		"unknown text":       {npmPackage{licence: "MIT", text: "Do as you like."}, "LICENSE holds unrecognised text"},
		"extra condition":    {npmPackage{licence: "MIT", text: mit + "\nThe Software may not be used on Sundays."}, "LICENSE holds unrecognised text"},
		"not allowed":        {npmPackage{licence: "MPL-2.0", text: full(t, "MPL-2.0", "A")}, "LICENSE holds or names MPL-2.0, which is not allowed"},
		"only named":         {npmPackage{licence: "MIT", text: mit + "\nParts are under the LGPL."}, "LICENSE holds or names LGPL"},
		"EPL elsewhere":      {npmPackage{licence: "EPL-2.0", text: epl}, "LICENSE holds or names EPL-2.0, which is not allowed"},
		"no licence named":   {npmPackage{text: mit}, "it names no licence"},
		"no licence file":    {npmPackage{licence: "MIT"}, "it has no licence file"},
		"says another":       {npmPackage{licence: "ISC", text: mit}, "it says its licence is ISC, but its files hold MIT"},
		"a choice":           {npmPackage{licence: "(MIT OR Apache-2.0)", text: mit}, "it offers a choice"},
		"other NC licence":   {npmPackage{licence: "MIT", text: mit + "\nThe docs are under CC BY-NC-SA 4.0."}, "LICENSE holds or names CC-BY with NC, ND or SA"},
		"deeper down":        {npmPackage{licence: "MIT", text: mit, more: map[string]string{"dist/vendor/LICENSE.txt": gpl}}, "dist/vendor/LICENSE.txt holds or names GPL"},
		"licence folder":     {npmPackage{licence: "MIT", text: mit, more: map[string]string{"LICENSES/other.txt": gpl}}, "LICENSES/other.txt holds or names GPL"},
		"nested licences":    {npmPackage{licence: "MIT", text: mit, more: map[string]string{"LICENSES/vendor/other.txt": gpl}}, "LICENSES/vendor/other.txt holds or names GPL"},
		"nested, unknown":    {npmPackage{licence: "MIT", text: mit, more: map[string]string{"LICENSES/vendor/other.txt": "Do as you like."}}, "LICENSES/vendor/other.txt holds unrecognised text"},
		"name at the end":    {npmPackage{licence: "MIT", text: mit, more: map[string]string{"GPL-LICENSE": gpl}}, "GPL-LICENSE holds or names GPL"},
		"only its name":      {npmPackage{licence: "MIT", text: mit, more: map[string]string{"lgpl.txt": "Lesser General Public License"}}, "lgpl.txt holds or names LGPL"},
		"advertising clause": {npmPackage{licence: "BSD-4-Clause", text: advertising(t)}, "LICENSE holds unrecognised text"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.pkg.version = "3.2.1"
			root := newRepo(t).npm(t, map[string]npmPackage{"odd": tc.pkg}).write(t)
			_, err := update(root, testPolicy)
			if err == nil || !strings.Contains(err.Error(), "npm package odd 3.2.1: "+tc.want) {
				t.Fatalf("update = %v, want %q", err, tc.want)
			}
			if err := check(root, testPolicy); err == nil || errors.Is(err, ErrStale) {
				t.Errorf("check = %v, want the same problem", err)
			}
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(File))); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the file was written: %v", err)
			}
		})
	}
}

// advertising is the old BSD licence: the usual text with one more condition.
func advertising(t *testing.T) string {
	return strings.Replace(full(t, "BSD-3-Clause", "A"), " Neither the",
		"All advertising materials mentioning this software must display an acknowledgement.\n\nNeither the", 1)
}

func TestGoModuleProblems(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(repo)
		want   string
	}{
		"no file": {
			func(r repo) { delete(r, "win/LICENSE") },
			"Go module example.com/win v1.2.0: it has no licence file",
		},
		"only a notice": {
			func(r repo) { delete(r, "win/LICENSE"); r["win/NOTICE"] = "Win\nCopyright 2020 Win Inc." },
			"Go module example.com/win v1.2.0: none of its files (NOTICE) holds a licence",
		},
		"not allowed": {
			func(r repo) { r["dep/used/LICENSE"] = gpl },
			"Go module example.com/dep v1.0.0: used/LICENSE holds or names GPL",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t).npm(t, nil)
			tc.change(r)
			if err := check(r.write(t), testPolicy); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("check = %v, want %q", err, tc.want)
			}
		})
	}
}

// A recorded answer holds for exactly what it records.
func TestRecordedAnswers(t *testing.T) {
	mit := full(t, "MIT", "A")
	elk := npmPackage{version: "1.0.0", licence: "EPL-2.0 OR GPL-3.0-or-later",
		text: full(t, "EPL-2.0", "A") + "\nSecondary licence: GNU General Public License v3.0 or later"}
	elkPolicy := testPolicy
	elkPolicy.choices = nucleusPolicy.choices[:1]
	gapPolicy := testPolicy
	gapPolicy.gaps = []gap{{Name: "bare", Version: "1.0.0", Declared: "MIT", Licence: "MIT", Text: mit, Reason: "No file."}}
	docs := mit + "\nThe documentation is under CC BY 4.0."
	reviewedPolicy := testPolicy
	reviewedPolicy.reviewed = []reviewed{{Name: "docs", File: "LICENSE", Sum: sum(clean([]byte(docs))), Found: []string{"CC-BY"}, Reason: "Only the docs."}}

	for name, tc := range map[string]struct {
		policy policy
		npm    string
		pkg    npmPackage
		want   string // in the file, or in the error
		fails  bool
	}{
		"choice":            {elkPolicy, "elkjs", elk, "https://github.com/kieler/elkjs, version 1.0.0", false},
		"another choice":    {elkPolicy, "elkjs", npmPackage{version: "2.0.0", licence: "EPL-2.0 OR MIT", text: elk.text}, "it offers a choice", true},
		"choice not needed": {elkPolicy, "elkjs", npmPackage{version: "2.0.0", licence: "EPL-2.0", text: full(t, "EPL-2.0", "A")}, "recorded choice no longer fits", true},
		"gap":               {gapPolicy, "bare", npmPackage{version: "1.0.0", licence: "MIT"}, "Note: No file.", false},
		"gap, new licence":  {gapPolicy, "bare", npmPackage{version: "1.0.0", licence: "ISC"}, "it has no licence file", true},
		"gap, new version":  {gapPolicy, "bare", npmPackage{version: "1.1.0", licence: "MIT"}, "it has no licence file", true},
		"gap filled":        {gapPolicy, "bare", npmPackage{version: "1.0.0", licence: "MIT", text: mit}, "recorded gap no longer fits", true},
		"reviewed":          {reviewedPolicy, "docs", npmPackage{version: "1.0.0", licence: "MIT", text: docs}, "Note: Only the docs.", false},
		"reviewed, more":    {reviewedPolicy, "docs", npmPackage{version: "1.0.0", licence: "MIT", text: docs + gpl}, "holds or names GPL", true},
		// The same licences, but they may cover something else now.
		"reviewed, changed": {reviewedPolicy, "docs", npmPackage{version: "1.0.0", licence: "MIT", text: docs + " So is some code."}, "LICENSE changed since someone read it", true},
	} {
		t.Run(name, func(t *testing.T) {
			root := newRepo(t).npm(t, map[string]npmPackage{tc.npm: tc.pkg}).write(t)
			_, err := update(root, tc.policy)
			if tc.fails {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("update = %v, want %q", err, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
			if err != nil || !strings.Contains(string(raw), tc.want) {
				t.Errorf("the file lacks %q (%v)", tc.want, err)
			}
		})
	}
}

// Only the part of a builder's licence that is about its own code is listed.
func TestBuilders(t *testing.T) {
	mit := full(t, "MIT", "The Builders")
	pol := testPolicy
	pol.builders = []builder{{Name: "build", File: "LICENSE.md", Until: "# Bundled", Note: "Only its helpers."}}
	r := newRepo(t).npm(t, map[string]npmPackage{"build": {version: "2.0.0", licence: "MIT", dev: true}})
	r["web/node_modules/build/package.json"] = `{"version": "2.0.0"}`
	r["web/node_modules/build/LICENSE.md"] = mit + "\n# Bundled\n" + gpl
	root := r.write(t)
	if _, err := update(root, pol); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(raw); !strings.Contains(text, "The Builders") || !strings.Contains(text, "Note: Only its helpers.") || strings.Contains(text, gpl) {
		t.Errorf("the file has the wrong part of the builder's licence:\n%s", text)
	}
	r["web/node_modules/build/LICENSE.md"] = mit + "\n" + gpl
	if err := check(r.write(t), pol); err == nil || !strings.Contains(err.Error(), "correct it in builders") {
		t.Errorf("check without the heading = %v", err)
	}
	pol.builders[0].Name = "gone"
	if err := check(r.write(t), pol); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("check of a builder that is gone = %v", err)
	}
}

func TestNotInstalled(t *testing.T) {
	packages := map[string]npmPackage{"left": {version: "1.0.0", licence: "MIT", text: full(t, "MIT", "A")}}
	missing := newRepo(t).npm(t, packages)
	delete(missing, "web/node_modules/left/package.json")
	delete(missing, "web/node_modules/left/LICENSE")
	old := newRepo(t).npm(t, packages)
	old["web/node_modules/left/package.json"] = `{"version": "0.9.0"}`
	for want, r := range map[string]repo{
		"npm package left 1.0.0 is not installed: run npm ci":            missing,
		"npm package left 1.0.0: version 0.9.0 is installed: run npm ci": old,
	} {
		if err := check(r.write(t), testPolicy); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("check = %v, want %q", err, want)
		}
	}
}

func TestRecognise(t *testing.T) {
	for _, tm := range []struct{ file, licence string }{
		{"MIT", "MIT"}, {"ISC", "ISC"}, {"0BSD", "0BSD"}, {"BSD-2-Clause", "BSD-2-Clause"}, {"BSD-3-Clause", "BSD-3-Clause"},
		{"BSD-3-Clause.name", "BSD-3-Clause"}, {"Apache-2.0", "Apache-2.0"}, {"Apache-2.0.notice", "Apache-2.0"},
		{"Unlicense", "Unlicense"}, {"OFL-1.1", "OFL-1.1"}, {"EPL-2.0", "EPL-2.0"}, {"MPL-2.0", "MPL-2.0"},
		{"public-domain.sqlite", publicDomain},
	} {
		text := full(t, tm.file, "Ünal & Co <a@example.com>")
		// Copies differ in line breaks, case and quotes.
		copied := strings.ReplaceAll(strings.ToUpper(strings.ReplaceAll(text, "\n", "\r\n * ")), `"`, "“")
		for _, x := range []string{text, copied} {
			if got := recognise(x, true); !slices.Equal(got, []string{tm.licence}) {
				t.Errorf("%s = %v", tm.file, got)
			}
		}
	}
	for _, more := range []string{
		"You must display an acknowledgement in the user interface.",
		"This software may only be used for personal purposes.",
		"Use by military organisations is forbidden.",
		"The Software shall only be used for Good.",
		"Parts are licensed under the PolyForm Small Business License 1.0.0.",
		"Parts are licensed under the Example License.",
		"Parts are under the Python Software Foundation License Version 2.",
	} {
		if got := recognise(full(t, "MIT", "A")+"\n"+more, true); slices.Equal(got, []string{"MIT"}) {
			t.Errorf("%q was not noticed", more)
		}
	}
	both := full(t, "MIT", "A") + "\n\n" + full(t, "ISC", "B")
	if got := recognise(both, true); !slices.Equal(got, []string{"ISC", "MIT"}) {
		t.Errorf("two licences = %v", got)
	}
	if got := recognise("Copyright A", false); len(got) != 0 {
		t.Errorf("a notice without a licence = %v", got)
	}
}

// The copies of Go's own files are those of the Go that builds this.
func TestGoLicenceIsCurrent(t *testing.T) {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range goItself().Files {
		raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), f.Name))
		if errors.Is(err, os.ErrNotExist) {
			t.Skipf("this Go has no %s file", f.Name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal([]byte(clean(raw)), []byte(f.Text)) {
			t.Errorf("tools/licences/golang/%s is out of date: copy it from this Go", f.Name)
		}
	}
}
