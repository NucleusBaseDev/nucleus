package sqlite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// ManifestName is the manifest file of a backup set.
const ManifestName = "manifest.json"

// manifestVersion is the format of the sets this build writes. Version 2 added
// pages/: a build that reads only version 1 refuses the set by its version,
// before it writes anything. Version 1 and older sets without a version still
// restore.
const manifestVersion = 2

// pagesPrefix starts the paths of the Markdown copies of pages, which a
// restore checks and leaves out.
const pagesPrefix = "pages/"

// Manifest describes a backup set.
type Manifest struct {
	ManifestVersion int `json:"manifest_version,omitempty"`
	// Version is the version of the binary that wrote the set.
	Version   string `json:"version"`
	CreatedAt string `json:"created_at"`
	// PagesMissing is how many pages have no Markdown copy in pages/.
	PagesMissing int            `json:"pages_missing,omitempty"`
	Files        []ManifestFile `json:"files"`
}

// ManifestFile is one file of a set. Path is slash-separated and relative
// to the set folder.
type ManifestFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	// Kind and UserVersion are set for SQLite files only.
	Kind        pipeline.FileKind `json:"kind,omitempty"`
	UserVersion *int              `json:"user_version,omitempty"`
}

// finishSet writes the manifest and flushes the directory entries it
// describes. dirs starts with the ancestors of set, outermost first.
func finishSet(set string, man Manifest, versions map[string]int, dirs []string) error {
	err := filepath.WalkDir(set, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		rel, err := filepath.Rel(set, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		size, sum, err := hashFile(p)
		if err != nil {
			return err
		}
		f := ManifestFile{Path: rel, Size: size, SHA256: sum}
		if v, ok := versions[rel]; ok {
			f.Kind, f.UserVersion = sqliteKind(rel), &v
		}
		man.Files = append(man.Files, f)
		return nil
	})
	if err != nil {
		return fmt.Errorf("backup: manifest: %w", err)
	}
	sort.Slice(man.Files, func(i, j int) bool { return man.Files[i].Path < man.Files[j].Path })
	// One field per line, unescaped: the helper scripts read it without a
	// JSON parser.
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(man); err != nil {
		return err
	}
	if err := writeFileSync(filepath.Join(set, ManifestName), b.Bytes()); err != nil {
		return fmt.Errorf("backup: manifest: %w", err)
	}
	// WalkDir visits parents first. Flush the entries in each child
	// before its name in the parent, including the set and its manifest.
	for _, dir := range slices.Backward(dirs) {
		if err := syncBackupDir(dir); err != nil {
			return fmt.Errorf("backup: sync directory %s: %w", dir, err)
		}
	}
	return nil
}

// ReadManifest reads and checks the manifest of the set at dir: every path
// is one a set may hold, and SQLite files carry their kind and version.
func ReadManifest(dir string) (Manifest, error) {
	var man Manifest
	b, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return man, fmt.Errorf("%s is not a backup set: %w", dir, err)
	}
	if err := json.Unmarshal(b, &man); err != nil {
		return man, fmt.Errorf("%s: %w", ManifestName, err)
	}
	// Only an omitted version identifies a legacy set.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return man, err
	}
	if _, present := fields["manifest_version"]; present && (man.ManifestVersion < 1 || man.ManifestVersion > manifestVersion) {
		return man, fmt.Errorf("unsupported manifest_version %d", man.ManifestVersion)
	}
	if strings.TrimSpace(man.Version) == "" {
		return man, fmt.Errorf("%s: missing binary version", ManifestName)
	}
	if _, err := time.Parse(time.RFC3339, man.CreatedAt); err != nil {
		return man, fmt.Errorf("%s: invalid created_at: %w", ManifestName, err)
	}
	seen := map[string]bool{}
	for _, f := range man.Files {
		if !validSetPath(f.Path) || seen[f.Path] {
			return man, fmt.Errorf("%s: unexpected file %q", ManifestName, f.Path)
		}
		seen[f.Path] = true
		if k := sqliteKind(f.Path); k != f.Kind || (k != "") != (f.UserVersion != nil) {
			return man, fmt.Errorf("%s: %s: wrong kind or user_version", ManifestName, f.Path)
		}
	}
	if !seen["instance.db"] {
		return man, fmt.Errorf("%s: the set has no instance.db", ManifestName)
	}
	return man, nil
}

// sqliteKind is the file kind of a SQLite path in a set ("" if none).
func sqliteKind(rel string) pipeline.FileKind {
	if rel == "instance.db" {
		return pipeline.FileInstance
	}
	if id, ok := strings.CutSuffix(strings.TrimPrefix(rel, "orgs/"), ".db"); ok && strings.HasPrefix(rel, "orgs/") && orgIDPattern.MatchString(id) {
		return pipeline.FileOrg
	}
	return ""
}

// validSetPath reports whether rel is a path a set may hold: instance.db,
// orgs/<id>.db, orgs/<id>/files/..., certs/... or pages/....
func validSetPath(rel string) bool {
	if rel == "" || path.Clean(rel) != rel || path.IsAbs(rel) || strings.HasPrefix(rel, "../") || rel == ".." ||
		strings.Contains(rel, "\\") {
		return false
	}
	if sqliteKind(rel) != "" {
		return true
	}
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		if p == "." || p == ".." || p == "" {
			return false
		}
	}
	switch {
	case (parts[0] == "certs" || parts[0] == "pages") && len(parts) >= 2:
		return true
	case parts[0] == "orgs" && len(parts) >= 4 && orgIDPattern.MatchString(parts[1]) && parts[2] == "files":
		return true
	}
	return false
}
