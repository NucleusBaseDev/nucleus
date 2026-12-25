package licences

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The texts the recogniser knows. A <<n>> stands for up to n words that differ
// from package to package, such as the name of a copyright holder.
//
//go:embed texts/*.txt
var textFiles embed.FS

// template is one known text. An empty licence is a passage that adds no
// licence of its own, such as Google's patent grant for Go.
type template struct {
	licence string
	words   *regexp.Regexp
}

var templates = []template{
	known("Apache-2.0", "Apache-2.0.txt"),
	known("Apache-2.0", "Apache-2.0.notice.txt"),
	known("EPL-2.0", "EPL-2.0.txt"),
	known("MPL-2.0", "MPL-2.0.txt"),
	known("OFL-1.1", "OFL-1.1.txt"),
	known("Unlicense", "Unlicense.txt"),
	known(publicDomain, "public-domain.sqlite.txt"),
	known("MIT", "MIT.txt"),
	known("ISC", "ISC.txt"),
	known("0BSD", "0BSD.txt"),
	known("BSD-3-Clause", "BSD-3-Clause.txt"),
	known("BSD-3-Clause", "BSD-3-Clause.name.txt"),
	known("BSD-2-Clause", "BSD-2-Clause.txt"),
	known("", "known.go-patents.txt"),
	known("", "known.musl-headers.txt"),
	known("", "known.musl-domain.txt"),
}

const publicDomain = "public domain"

// mention is a licence that a text only names, or that has no template.
type mention struct {
	licence string
	words   *regexp.Regexp
}

// mentions are looked for in what is left once the known texts are taken out.
// Licences on the allowed list aren't here: naming one changes nothing.
var mentions = []mention{
	{"AGPL", regexp.MustCompile(`\b(affero|agpl)`)},
	{"LGPL", regexp.MustCompile(`\b(lesser general public|library general public|lgpl)`)},
	{"GPL", regexp.MustCompile(`\b(gnu general public|gpl)`)},
	{"MPL-2.0", regexp.MustCompile(`\b(mozilla public|mpl)\b`)},
	{"EPL", regexp.MustCompile(`\b(eclipse public|epl)\b`)},
	{"CDDL", regexp.MustCompile(`\b(common development and distribution|cddl)\b`)},
	{"EUPL", regexp.MustCompile(`\b(european union public|eupl)\b`)},
	{"MS-PL", regexp.MustCompile(`\bmicrosoft public`)},
	{"SSPL", regexp.MustCompile(`\b(server side public|sspl)\b`)},
	{"BUSL", regexp.MustCompile(`\b(business source|busl)\b`)},
	{"Elastic", regexp.MustCompile(`\belastic licen[cs]e\b`)},
	{"Artistic", regexp.MustCompile(`\bartistic licen[cs]e\b`)},
	{"Commons Clause", regexp.MustCompile(`\bcommons clause\b`)},
	{"CC0-1.0", regexp.MustCompile(`\bcc0\b|\bpublicdomain zero\b`)},
	{"CC-BY with NC, ND or SA", regexp.MustCompile(`\bcc by (nc|nd|sa)\b|\b(attribution|by) (non ?commercial|no ?deriv\w*|share ?alike|nc|nd|sa)\b`)},
	{"CC-BY", regexp.MustCompile(`\bcreative ?commons (attribution|org licenses)|\bcc by\b`)},
	{"PolyForm", regexp.MustCompile(`\bpolyform\b`)},
	{"PSF", regexp.MustCompile(`\bpython software foundation\b`)},
}

// terms are words that grant or limit something. Left over outside every known
// text, they mean there is a licence, or a condition, nobody has read.
var terms = regexp.MustCompile(`\b(hereby grant(ed|s)?|permission (is|to (use|copy))|redistribution and use|redistributions (of|in)|` +
	`must|(may|shall) (not|only)|only be used|(is|are) only|non ?commercial|commercial|prohibited|forbidden|restricted|(un|re)?licen[cs]ed (under|to)|evil|good)\b`)

// named is "licensed under" with a licence that is allowed or in mentions,
// which says nothing new, and three remarks in the notices of modernc.org/libc
// and modernc.org/sqlite: two about musl's own parts, and one about sponsors'
// logos.
var named = regexp.MustCompile(`\blicensed under (((the|an?|following|standard|2|two|clause) )*(mit|bsd|isc|apache|sil open font|cc by)|` +
	`terms compatible with the above mit license|extremely permissive terms|this project s license)\b`)

func known(licence, file string) template {
	raw, err := textFiles.ReadFile(path.Join("texts", file))
	if err != nil {
		panic(err) // embedded: a wrong name fails every test
	}
	counts := gaps(string(raw))
	var b strings.Builder
	for i, part := range regexp.MustCompile(`<<\d+>>`).Split(string(raw), -1) {
		if i > 0 {
			b.WriteString(`(?: \S+){0,` + strconv.Itoa(counts[i-1]) + `}?`)
		}
		if w := words(part); w != "" {
			b.WriteString(regexp.QuoteMeta(" " + w))
		}
	}
	return template{licence, regexp.MustCompile(b.String() + `\b`)}
}

func gaps(raw string) []int {
	var out []int
	for _, m := range regexp.MustCompile(`<<(\d+)>>`).FindAllStringSubmatch(raw, -1) {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			panic(err) // only digits match
		}
		out = append(out, n)
	}
	return out
}

var (
	notWords = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	https    = regexp.MustCompile(`\bhttps\b`)
)

// words is text without what differs between copies of the same licence: case,
// line breaks, quotes, list marks and http or https.
func words(text string) string {
	w := strings.TrimSpace(notWords.ReplaceAllString(strings.ToLower(text), " "))
	return https.ReplaceAllString(w, "http")
}

// recognise names every licence in text, sorted: the ones whose text it holds,
// the ones outside the allowed list that it only mentions, and an
// "unrecognised" entry when it holds terms that no known text explains. That
// entry has a hash of those words, so it names one exact text. mustHave says
// that a text without any licence is unrecognised too: a LICENSE file, but not
// a NOTICE.
func recognise(text string, mustHave bool) []string {
	left := " " + words(text)
	var found []string
	for _, t := range templates {
		cut := t.words.ReplaceAllString(left, " |")
		if cut != left && t.licence != "" {
			found = append(found, t.licence)
		}
		left = cut
	}
	for _, m := range mentions {
		// The text of a licence can be followed by advice that names it.
		whole := slices.ContainsFunc(found, func(l string) bool { return isFamily(m.licence, l) })
		if !whole && m.words.MatchString(left) {
			found = append(found, m.licence)
		}
	}
	if terms.MatchString(named.ReplaceAllString(left, " |")) || mustHave && len(found) == 0 {
		found = append(found, fmt.Sprintf("%s (%s)", unrecognised, sum(left)))
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// sum is short for one exact text.
func sum(text string) string {
	s := sha256.Sum256([]byte(text))
	return hex.EncodeToString(s[:6])
}

const unrecognised = "unrecognised text"

// isFamily says that name is licence, or the family it is of: GPL for
// GPL-3.0-or-later.
func isFamily(name, licence string) bool {
	return name == licence || strings.HasPrefix(licence, name+"-")
}
