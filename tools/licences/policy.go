package licences

import (
	"fmt"
	"slices"
	"strings"
)

// policy is what may be in the binary, and the recorded answers where a
// package's own details aren't enough. Each answer holds only for exactly what
// it records: when the package changes, the check fails until someone has read
// the new text, and so does an answer that nothing needs any more.
type policy struct {
	// allowed licences may be distributed with Apache-2.0 code.
	allowed []string
	// only are allowed for the named packages and no others.
	only map[string][]string
	// builders are development packages that write code of their own into the
	// web app.
	builders []builder
	// choices are the packages that offer several licences.
	choices []choice
	// gaps are the packages whose own details miss something.
	gaps []gap
	// reviewed are the files that name something outside the allowed list
	// which doesn't cover anything in the binary.
	reviewed []reviewed
}

type builder struct {
	Name string
	// Until starts the part of its LICENSE that is about code it doesn't write
	// into the web app: that part is left out. "" keeps the whole file.
	File, Until string
	Note        string
}

type choice struct {
	Name, Declared, Chosen string
	// Note is printed with the package. {version} is the package's version.
	Note string
}

type gap struct {
	Name, Version string
	Declared      string // what the lock file says: "" for nothing
	Licence       string
	Text          string // the licence text, when the package has none
	Reason        string
}

type reviewed struct {
	Name, File string
	Sum        string   // of the text that was read: see sum
	Found      []string // exactly what the check reports for the file
	Reason     string
}

var nucleusPolicy = policy{
	// Owner, 2026-12-25.
	allowed: []string{
		"0BSD", "Apache-2.0", "BSD-2-Clause", "BSD-3-Clause", "ISC", "MIT", "OFL-1.1", "Unlicense", publicDomain,
	},
	only: map[string][]string{"EPL-2.0": {"elkjs"}},
	builders: []builder{
		{
			Name: "rolldown", File: "LICENSE",
			Note: "Builds the web app. Only the small helpers that it writes into the app are part of Nucleus.",
		},
		{
			Name: "vite", File: "LICENSE.md", Until: "# Licenses of bundled dependencies",
			Note: "Builds the web app. Only the small helpers that it writes into the app are part of Nucleus.",
		},
	},
	choices: []choice{
		{
			Name: "elkjs", Declared: "EPL-2.0 OR GPL-3.0-or-later", Chosen: "EPL-2.0",
			Note: "Offered under EPL-2.0 or GPL-3.0-or-later; Nucleus distributes it under EPL-2.0. " +
				"Its source code is available at https://github.com/kieler/elkjs, version {version}, under the same licence. " +
				"It is also inside mermaid.",
		},
		{
			Name: "dompurify", Declared: "(MPL-2.0 OR Apache-2.0)", Chosen: "Apache-2.0",
			Note: "Offered under MPL-2.0 or Apache-2.0; Nucleus distributes it under Apache-2.0.",
		},
	},
	gaps: []gap{
		{
			Name: "khroma", Version: "2.1.0", Licence: "MIT",
			Reason: "Its package.json names no licence. The licence file in the package is MIT.",
		},
		{
			Name: "react-remove-scroll-bar", Version: "2.3.8", Declared: "MIT", Licence: "MIT",
			Text: "MIT License\n\nCopyright (c) Anton Korzunov\n\n" + mitText(),
			Reason: "Its package.json says MIT, but the package has no licence file. " +
				"This is the standard MIT text, with the author that its package.json names.",
		},
	},
	reviewed: []reviewed{
		{
			Name: "github.com/modelcontextprotocol/go-sdk", File: "LICENSE", Sum: "d426d9220d23", Found: []string{"CC-BY"},
			Reason: "CC-BY-4.0 covers only its documentation, which is not part of Nucleus.",
		},
		{
			Name: "modernc.org/memory", File: "LICENSE-LOGO", Sum: "ce9c578c2968", Found: []string{"unrecognised text (eb894793a4a0)"},
			Reason: "LICENSE-LOGO is the address of its logo's origin. The logo is not part of Nucleus.",
		},
		{
			Name: "modernc.org/sqlite", File: "LICENSE-3RD-PARTY.md", Sum: "b72c0d9bdf26", Found: []string{"MPL-2.0"},
			Reason: "MPL-2.0 covers only github.com/hashicorp/golang-lru, which is not part of Nucleus.",
		},
		{
			Name: "lodash-es", File: "LICENSE", Sum: "2314aa0e2bae", Found: []string{"CC0-1.0"},
			Reason: "CC0-1.0 covers only the sample code in its documentation, which is not part of Nucleus.",
		},
	},
}

func mitText() string {
	raw, err := textFiles.ReadFile("texts/MIT.txt")
	if err != nil {
		panic(err) // embedded
	}
	return string(raw)
}

// judge holds what is wrong with the packages, and which answers were used.
type judge struct {
	policy   policy
	used     map[string]bool
	problems []string
}

func (j *judge) fail(p pkg, format string, args ...any) {
	j.problems = append(j.problems, fmt.Sprintf("%s: %s", p, fmt.Sprintf(format, args...)))
}

// judge decides p's licences and notes, or records what is wrong with it.
func (j *judge) judge(p pkg) pkg {
	declared, declined := j.declared(&p)
	var has []string
	for i := range p.Files {
		f := &p.Files[i]
		found := j.review(&p, *f)
		kept := slices.DeleteFunc(slices.Clone(found), func(l string) bool {
			// A text can name only the family of a licence that wasn't chosen.
			return slices.ContainsFunc(declined, func(d string) bool { return isFamily(l, d) })
		})
		// A file that holds only licences Nucleus didn't choose is left out.
		f.skip = len(found) > 0 && len(kept) == 0
		has = append(has, kept...)
		for _, l := range kept {
			j.allow(p, *f, l)
		}
	}
	slices.Sort(has)
	p.Licences = slices.Compact(has)
	if len(p.Licences) == 0 && len(p.Files) > 0 {
		j.fail(p, "none of its files (%s) holds a licence. Find out what its licence is, and record it in gaps in %s", names(p.Files), policyFile)
	}
	for _, d := range declared {
		if !slices.Contains(p.Licences, d) && len(p.Files) > 0 {
			j.fail(p, "it says its licence is %s, but its files hold %s", d, orNothing(p.Licences))
		}
	}
	return p
}

// declared is what p says about itself once a recorded answer is applied, and
// the licences that were on offer and not chosen.
func (j *judge) declared(p *pkg) (licences, declined []string) {
	expr := p.Declared
	if g := j.gap(*p); g != nil {
		expr = g.Licence
		p.Notes = append(p.Notes, g.Reason)
		if g.Text != "" {
			p.Files = append(p.Files, file{Name: "(added)", Text: clean([]byte(g.Text))})
		}
	}
	if len(p.Files) == 0 {
		j.fail(*p, "it has no licence file. Find out what its licence is, and record it in gaps in %s", policyFile)
	}
	if p.Source == golang {
		return nil, nil // a Go module names no licence: only its files do
	}
	if expr == "" {
		j.fail(*p, "it names no licence. Find out what its licence is, and record it in gaps in %s", policyFile)
		return nil, nil
	}
	if !strings.Contains(expr, " OR ") {
		return strings.Split(strings.Trim(expr, "()"), " AND "), nil
	}
	for i, c := range j.policy.choices {
		if c.Name == p.Name && c.Declared == expr {
			j.used[fmt.Sprint("choice ", i)] = true
			p.Notes = append(p.Notes, strings.ReplaceAll(c.Note, "{version}", p.Version))
			for _, l := range strings.Split(strings.Trim(expr, "()"), " OR ") {
				if l != c.Chosen {
					declined = append(declined, l)
				}
			}
			return []string{c.Chosen}, declined
		}
	}
	j.fail(*p, "it offers a choice, %s. Record which one Nucleus takes in choices in %s", expr, policyFile)
	return nil, nil
}

// gap is the recorded answer for p, if what it records still holds.
func (j *judge) gap(p pkg) *gap {
	for i, g := range j.policy.gaps {
		// A text is only added to a package that still has none.
		if g.Name == p.Name && g.Version == p.Version && g.Declared == p.Declared && (g.Text == "" || len(p.Files) == 0) {
			j.used[fmt.Sprint("gap ", i)] = true
			return &j.policy.gaps[i]
		}
	}
	return nil
}

// review is what f holds, without what a recorded review of exactly that
// answers.
func (j *judge) review(p *pkg, f file) []string {
	found := recognise(f.Text, f.isLicence())
	for i, r := range j.policy.reviewed {
		if r.Name != p.Name || r.File != f.Name {
			continue
		}
		if s := sum(f.Text); s != r.Sum {
			j.used[fmt.Sprint("reviewed ", i)] = true // not stale as well: this says it all
			j.fail(*p, "%s changed since someone read it. Read it again, then record its new sum, %s, in reviewed in %s", f.Name, s, policyFile)
			return found
		}
		outside := slices.DeleteFunc(slices.Clone(found), func(l string) bool { return j.allowed(*p, l) })
		if slices.Equal(outside, r.Found) {
			j.used[fmt.Sprint("reviewed ", i)] = true
			p.Notes = append(p.Notes, r.Reason)
			return slices.DeleteFunc(found, func(l string) bool { return slices.Contains(outside, l) })
		}
	}
	return found
}

func (j *judge) allowed(p pkg, licence string) bool {
	return slices.Contains(j.policy.allowed, licence) || slices.Contains(j.policy.only[licence], p.Name)
}

func (j *judge) allow(p pkg, f file, licence string) {
	switch {
	case j.allowed(p, licence):
	case strings.HasPrefix(licence, unrecognised):
		j.fail(p, "%s holds %s, which no known licence explains. Read it, then ask the owner", f.Name, licence)
	default:
		j.fail(p, "%s holds or names %s, which is not allowed. Use another package, or ask the owner", f.Name, licence)
	}
}

// unused adds a problem for each recorded answer that nothing needed.
func (j *judge) unused() {
	stale := func(kind string, i int, name string) {
		if !j.used[fmt.Sprint(kind, " ", i)] {
			j.problems = append(j.problems, fmt.Sprintf(
				"%s: the recorded %s no longer fits the package. Read what changed, then correct or remove it in %s", name, kind, policyFile))
		}
	}
	for i, c := range j.policy.choices {
		stale("choice", i, c.Name)
	}
	for i, g := range j.policy.gaps {
		stale("gap", i, g.Name)
	}
	for i, r := range j.policy.reviewed {
		stale("reviewed", i, r.Name+" "+r.File)
	}
}

func names(files []file) string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Name
	}
	return strings.Join(out, ", ")
}

func orNothing(licences []string) string {
	if len(licences) == 0 {
		return "none"
	}
	return strings.Join(licences, ", ")
}
