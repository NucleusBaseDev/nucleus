package backup

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Limits in bytes, which are never fewer than the UTF-16 units Windows
// counts. Windows opens paths of up to 259 units everywhere, so a path in the
// set leaves about 60 for the folder the set is in.
const (
	maxPath = 200
	// maxName caps a folder's or a page's name, its ending included, and
	// maxTopName an organization's and a workspace's, which are in every path.
	maxName    = 80
	maxTopName = 40
	// maxFolderPath caps a folder's path, so that a page's name always has at
	// least 60. A folder past it moves to deepDir.
	maxFolderPath = maxPath - 61
)

const (
	pagesDir = "pages"
	// deepDir, in a workspace's folder, holds the folders whose own path would
	// be too long.
	deepDir = "_deep"
	// otherDir, in pagesDir, holds the pages whose path the file system
	// refused, by their ids.
	otherDir  = "_other"
	indexName = "README.md"
	pageExt   = ".md"
)

// reservedName matches the device names Windows refuses for a file, with any
// ending.
var reservedName = regexp.MustCompile(`(?i)^(?:CON|PRN|AUX|NUL|CONIN\$|CONOUT\$|CLOCK\$|(?:COM|LPT)[0-9¹²³]) *(?:\.|$)`)

// writable reports whether every file system takes r in a name. Apple's
// refuses code points that no character has; the private ones are for apps.
func writable(r rune) bool {
	return (unicode.IsGraphic(r) || unicode.In(r, unicode.Cf, unicode.Co)) && !strings.ContainsRune(`<>:"/\|?*`, r)
}

// safeName is name as a file name that macOS, Linux and Windows accept, of at
// most limit bytes: one path element, never empty, "." or "..".
func safeName(name string, limit int) string {
	name = norm.NFC.String(strings.ToValidUTF8(name, "_"))
	name = strings.Map(func(r rune) rune {
		if writable(r) {
			return r
		}
		return '_'
	}, name)
	name = strings.TrimFunc(name, trimmed)
	if name == "" {
		name = "untitled"
	}
	// Cut first: a cut can leave a device name.
	name = cut(name, limit)
	if reservedName.MatchString(name) {
		name = cut("_"+name, limit)
	}
	return name
}

// trimmed reports whether a name may not start or end with r.
func trimmed(r rune) bool { return r == '.' || shared.Invisible(r) }

// cut shortens s to at most limit bytes between two characters.
func cut(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return strings.TrimRightFunc(s[:limit], trimmed)
}

// entry is a name that needs a place in a folder.
type entry struct {
	id, name string
	ext      string // "" for a folder
	limit    int    // in bytes, with ext
}

func (e entry) safe() string { return safeName(e.name, e.limit-len(e.ext)) + e.ext }

// withID is the entry's name with the end of its id, which a UUIDv7 has at
// random; its start is the time and the same for pages made together.
func (e entry) withID(digits int) string {
	id := strings.ReplaceAll(e.id, "-", "")
	suffix := "~" + id[max(0, len(id)-digits):] + e.ext
	return safeName(e.name, e.limit-len(suffix)) + suffix
}

// fileNames gives the entries of one folder names that differ on a file
// system that ignores case and the Unicode form, by id. taken holds names
// that are in use. Entries whose names would be the same get the end of their
// id, except one that keeps its name unchanged, so a name depends on what is
// in the folder and not on the order.
func fileNames(entries []entry, taken ...string) map[string]string {
	used := map[string]bool{}
	for _, name := range taken {
		used[kb.FoldName(name)] = true
	}
	type group struct{ all, unchanged int }
	groups := map[string]group{}
	for _, e := range entries {
		safe := e.safe()
		g := groups[kb.FoldName(safe)]
		g.all++
		if safe == e.name+e.ext {
			g.unchanged++
		}
		groups[kb.FoldName(safe)] = g
	}
	out := make(map[string]string, len(entries))
	var clashing []entry
	for _, e := range entries {
		safe := e.safe()
		key := kb.FoldName(safe)
		g := groups[key]
		if used[key] || g.all > 1 && (g.unchanged != 1 || safe != e.name+e.ext) {
			clashing = append(clashing, e)
			continue
		}
		out[e.id] = safe
	}
	for _, name := range out {
		used[kb.FoldName(name)] = true
	}
	for _, e := range clashing {
		name := e.withID(8)
		if used[kb.FoldName(name)] {
			name = e.withID(32)
		}
		used[kb.FoldName(name)] = true
		out[e.id] = name
	}
	return out
}
