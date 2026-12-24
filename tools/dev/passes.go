package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Gate passes (AIO-75). Each gate that passes in `dev check` or `dev ship` is
// recorded on its own, in the user cache folder, keyed by a hash of the files
// that gate reads and the toolchain. A later run reuses the pass when the key
// is the same and what passed covers what is needed now. A failed e2e run is
// remembered in the checkout, so the next one runs only the specs that failed
// and those of the area the fix touches. When in doubt, a gate runs again.

// passVersion changes when the meaning of a record or a key does.
const passVersion = 1

const (
	passMaxAge = 14 * 24 * time.Hour
	passKeep   = 200
)

// everything in a coverage list stands for all tasks, specs or projects. An
// empty list covers nothing, so a damaged record is never reused.
const everything = "*"

// A coverage is what of a gate was, or must be, run.
type coverage struct {
	Areas    []string `json:"areas"`    // task areas (go, web, docs)
	Specs    []string `json:"specs"`    // e2e: spec files under web/e2e
	Projects []string `json:"projects"` // e2e: Playwright projects
}

// covers says whether what c ran includes all of need.
func (c coverage) covers(need coverage) bool {
	in := func(have, want []string) bool {
		if slices.Contains(have, everything) {
			return true
		}
		if len(want) == 0 {
			return false
		}
		for _, w := range want {
			if !slices.Contains(have, w) {
				return false
			}
		}
		return true
	}
	return in(c.Areas, need.Areas) && in(c.Specs, need.Specs) && in(c.Projects, need.Projects)
}

// fullCoverage is all of a gate, as this platform runs it.
func fullCoverage(goos, gate string) coverage {
	all := []string{everything}
	c := coverage{Areas: all, Specs: all, Projects: all}
	if p := defaultProjects(goos); gate == "e2e" && p != nil {
		c.Projects = p
	}
	return c
}

// A gatePass is one gate that passed.
type gatePass struct {
	Version int       `json:"version"`
	Gate    string    `json:"gate"`
	Key     string    `json:"key"`  // gateKey of the code it passed on
	Tree    string    `json:"tree"` // that code's treeHash
	Base    string    `json:"base"` // its merge base with origin/main
	Cover   coverage  `json:"cover"`
	At      time.Time `json:"at"`

	file string // where it was read from
}

// passesDir is NUCLEUS_PASSES_DIR, else <user cache dir>/nucleus/gate-passes.
func passesDir() (string, error) {
	if d := os.Getenv("NUCLEUS_PASSES_DIR"); d != "" {
		return d, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "nucleus", "gate-passes"), nil
}

// codeState is the checkout's code as it is now: every tracked and untracked
// file (path to mode and blob), and where it left origin/main.
type codeState struct {
	tree  string
	base  string // "" without an origin/main
	tools string // toolchain
	files map[string]string
}

func readCode(root string) (codeState, error) {
	var c codeState
	var err error
	if c.tools, err = toolchain(root); err != nil {
		return c, err
	}
	if c.tree, err = treeHash(root); err != nil {
		return c, err
	}
	if c.files, err = treeFiles(root, c.tree); err != nil {
		return c, err
	}
	c.base, _ = output(root, "git", "merge-base", "HEAD", "origin/main")
	return c, nil
}

// toolchain names what runs the gates besides the code: the platform, Go,
// Node, and the commit Go lint compares with when it isn't origin/main. Everything else (lock files, configuration) is in the tree. Tests
// replace it.
var toolchain = func(root string) (string, error) {
	goVersion, err := output(root, "go", "env", "GOVERSION", "GOFLAGS")
	if err != nil {
		return "", err
	}
	node, err := output(root, "node", "--version")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(runtime.GOOS + "/" + runtime.GOARCH + " " + goVersion + " " + node + " " + os.Getenv("NUCLEUS_LINT_BASE")), nil
}

// treeFiles lists a tree's (or commit's) files with their mode and blob.
func treeFiles(root, tree string) (map[string]string, error) {
	out, err := output(root, "git", "ls-tree", "-r", "-z", "--full-tree", tree)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, e := range strings.Split(out, "\x00") {
		if meta, p, ok := strings.Cut(e, "\t"); ok {
			files[p] = meta
		}
	}
	return files, nil
}

// changedFiles is the paths that differ between two trees, sorted.
func changedFiles(a, b map[string]string) []string {
	var out []string
	for p, v := range a {
		if b[p] != v {
			out = append(out, p)
		}
	}
	for p := range b {
		if _, ok := a[p]; !ok {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// gateInput says whether a gate reads the file p: all of it, or only its
// name. A path no rule names is an input of every gate.
func gateInput(gate, p string) (reads, nameOnly bool) {
	switch pathScope(p) {
	case scopeDocs:
		// Only dev sync-skills --check reads any of these.
		return gate == "lint" && agentFile(p), false
	case scopeDevTool:
		// The e2e gate passes or fails by the quarantine list.
		return gate == "lint" || gate == "unit" || gate == "e2e" && p == quarantineFile, false
	}
	// No unit test reads a browser test, but narrow_test.go lists them.
	return true, gate == "unit" && strings.HasPrefix(p, "web/e2e/")
}

func agentFile(p string) bool {
	return strings.HasPrefix(p, ".agents/") || strings.HasPrefix(p, ".claude/") || strings.HasPrefix(p, ".codex/")
}

// gateKey is the hash of what the gate reads.
func gateKey(gate, tools string, files map[string]string) string {
	h := sha256.New()
	fmt.Fprintf(h, "v%d\x00%s\x00%s\x00", passVersion, gate, tools)
	for _, p := range slices.Sorted(maps.Keys(files)) {
		reads, nameOnly := gateInput(gate, p)
		if !reads {
			continue
		}
		v := files[p]
		if nameOnly {
			v = ""
		}
		fmt.Fprintf(h, "%s\x00%s\x00", p, v)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// savePass records p and drops old records.
func savePass(dir string, p gatePass) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p.Version = passVersion
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	cover, err := json.Marshal(p.Cover)
	if err != nil {
		return err
	}
	// The coverage is in the name, so a narrow pass never replaces a full one;
	// so is the tree, for the web build it names.
	id := sha256.Sum256([]byte(p.Key + p.Tree + p.Base + string(cover)))
	if err := writeFileAtomic(filepath.Join(dir, fmt.Sprintf("%s-%x.json", p.Gate, id[:12])), raw); err != nil {
		return err
	}
	return prunePasses(dir, time.Now())
}

// writeFileAtomic writes p through a temporary file, so another run never
// reads half of it.
func writeFileAtomic(p string, raw []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

func prunePasses(dir string, now time.Time) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type file struct {
		path string
		at   time.Time
	}
	var files []file
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			files = append(files, file{filepath.Join(dir, e.Name()), info.ModTime()})
		}
	}
	slices.SortFunc(files, func(a, b file) int { return b.at.Compare(a.at) })
	for i, f := range files {
		if i >= passKeep || now.Sub(f.at) > passMaxAge {
			if err := os.Remove(f.path); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

// loadPasses is the gate's records, newest first; one that can't be read is
// left out.
func loadPasses(dir, gate string) []gatePass {
	names, _ := filepath.Glob(filepath.Join(dir, gate+"-*.json"))
	var out []gatePass
	for _, n := range names {
		var p gatePass
		if ok, err := readJSON(n, &p); ok && err == nil && p.Version == passVersion && p.Gate == gate && p.Key != "" {
			p.file = n
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b gatePass) int { return b.At.Compare(a.At) })
	return out
}

// A failedE2E is a finished e2e gate that failed: on Tree, all of Cover
// passed except the spec files in Failed.
type failedE2E struct {
	Version int       `json:"version"`
	Tree    string    `json:"tree"`
	Base    string    `json:"base"`
	Tools   string    `json:"tools"`
	Cover   coverage  `json:"cover"`
	Failed  []string  `json:"failed"`
	At      time.Time `json:"at"`
}

func failedE2EFile(root string) string {
	return filepath.Join(root, "test-results", "dev", "e2e-failed-gate.json")
}

// A reuser answers which recorded passes hold for the code as it is now.
type reuser struct {
	root   string
	dir    string
	code   codeState
	own    []string          // the paths this branch or worktree changed
	behind bool              // the branch lacks commits of origin/main
	green  func() bool       // CI on origin/main succeeded
	moved  map[string]*moved // by the older base
}

// moved is what origin/main brought in since an older base: the current code
// with that undone, or ok false when passes don't survive it.
type moved struct {
	ok      bool
	files   map[string]string
	brought []string
}

// since looks at the commits a rebase from old to the current base brought
// in. Passes survive when they are only docs or dev tool files that don't run
// gates, and CI on origin/main is green: main's own run covers those files.
func (r *reuser) since(old string) *moved {
	if m, ok := r.moved[old]; ok {
		return m
	}
	m := &moved{}
	if r.moved == nil {
		r.moved = map[string]*moved{}
	}
	r.moved[old] = m
	if r.behind || !fullSHA.MatchString(old) || r.code.base == "" {
		return m
	}
	if _, err := output(r.root, "git", "merge-base", "--is-ancestor", old, r.code.base); err != nil {
		return m
	}
	before, err := treeFiles(r.root, old)
	if err != nil {
		return m
	}
	after, err := treeFiles(r.root, r.code.base)
	if err != nil {
		return m
	}
	m.brought = changedFiles(before, after)
	for _, p := range m.brought {
		// A pass may rest on a quarantine entry that main has removed.
		if pathScope(p) == scopeAll || p == quarantineFile {
			return m
		}
	}
	if !r.green() {
		return m
	}
	m.files = maps.Clone(r.code.files)
	for _, p := range m.brought {
		if v, ok := before[p]; ok {
			m.files[p] = v
		} else {
			delete(m.files, p)
		}
	}
	m.ok = true
	return m
}

// mixes says whether this change and the commits brought in both touch the
// dev tool, or both the agents' files, that the gate reads: main's CI covers
// its own part, but nothing has tested the two together. New Go lint rules
// haven't been run on this change either.
func (r *reuser) mixes(gate string, brought []string) bool {
	if gate == "lint" && slices.ContainsFunc(brought, func(p string) bool { return slices.Contains(lintRuleFiles, p) }) {
		return true
	}
	group := func(p string) string {
		if reads, _ := gateInput(gate, p); !reads {
			return ""
		}
		if agentFile(p) {
			return "agents"
		}
		if strings.HasPrefix(p, "tools/") {
			return "tools"
		}
		return ""
	}
	theirs := map[string]bool{}
	for _, p := range brought {
		theirs[group(p)] = true
	}
	return slices.ContainsFunc(r.own, func(p string) bool { g := group(p); return g != "" && theirs[g] })
}

// find is the recorded pass that covers need on the code as it is now.
func (r *reuser) find(gate string, need coverage) (gatePass, bool) {
	for _, p := range loadPasses(r.dir, gate) {
		if p.Cover.covers(need) && r.holds(p) {
			return p, true
		}
	}
	return gatePass{}, false
}

// holds says whether what p's gate read is the same in the code as it is now.
func (r *reuser) holds(p gatePass) bool {
	if p.Base == r.code.base || p.Tree == r.code.tree {
		return p.Key == gateKey(p.Gate, r.code.tools, r.code.files)
	}
	m := r.since(p.Base)
	return m.ok && !r.mixes(p.Gate, m.brought) && p.Key == gateKey(p.Gate, r.code.tools, m.files)
}

// dropPasses removes the gate's passes that could stand for code, whatever
// they cover: the gate has just failed on it.
func dropPasses(root, dir, gate string, code codeState) error {
	// Without own changes and with a green main, holds accepts the most.
	r := &reuser{root: root, dir: dir, code: code, green: func() bool { return true }}
	var errs []error
	for _, p := range loadPasses(dir, gate) {
		if p.Key == gateKey(gate, code.tools, code.files) || r.holds(p) {
			errs = append(errs, removeRetry(p.file))
		}
	}
	return errors.Join(errs...)
}

// An e2eResume is an e2e run that finishes an earlier, failed one: specs are
// what to run, and cover is what will have passed when they do.
type e2eResume struct {
	failed, fix []string
	specs       []string
	cover       coverage
}

// resume is how to finish the checkout's last failed e2e gate instead of
// running all of need: its failed specs, and the specs of what changed since.
// Not when the change since then reaches shared code.
func (r *reuser) resume(need coverage) (e2eResume, bool) {
	var res e2eResume
	var f failedE2E
	if ok, err := readJSON(failedE2EFile(r.root), &f); !ok || err != nil || f.Version != passVersion || len(f.Failed) == 0 || f.Tools != r.code.tools {
		return res, false
	}
	if f.Base != r.code.base && f.Tree != r.code.tree && !r.since(f.Base).ok {
		return res, false
	}
	then, err := treeFiles(r.root, f.Tree)
	if err != nil {
		return res, false
	}
	fix, _, whole := changeSpecs(r.root, changedFiles(then, r.code.files))
	if whole != "" {
		return res, false
	}
	for _, s := range f.Failed {
		if !specExists(r.root, s) {
			return res, false
		}
	}
	cover := f.Cover
	if !slices.Contains(cover.Specs, everything) {
		cover.Specs = sortedSet(append(slices.Clone(cover.Specs), fix...))
	}
	if !cover.covers(need) {
		return res, false
	}
	return e2eResume{failed: f.Failed, fix: fix, specs: sortedSet(append(slices.Clone(f.Failed), fix...)), cover: cover}, true
}

// A recorder records each gate of one run as it ends.
type recorder struct {
	root   string
	dir    string
	covers map[string]coverage
	plan   codeState // the code covers was worked out from
	before codeState // the code when the last gate ended
	err    error     // the code could not be read before the run
	out    io.Writer
}

func (r *recorder) note(format string, args ...any) {
	fmt.Fprintf(r.out, "note: "+format+"\n", args...)
}

// after records gate's result: a pass, or a finished e2e run's failed specs;
// neither when a file the gate reads changed while it ran. A failure also
// drops the passes that stood for this code. Failing to record is a note,
// never a failure.
func (r *recorder) after(gate string, res gateResult) {
	before, berr := r.before, r.err
	r.before, r.err = readCode(r.root)
	if errors.Is(res.err, errStopped) { // it didn't run (--no-wait)
		return
	}
	if err := errors.Join(berr, r.err); err != nil {
		r.note("the %s result is not recorded: %v", gate, err)
		return
	}
	now := r.before
	key := gateKey(gate, now.tools, now.files)
	if key != gateKey(gate, before.tools, before.files) {
		r.note("the code changed while %s ran; its result is not recorded", gate)
		return
	}
	var err error
	if res.err != nil {
		err = dropPasses(r.root, r.dir, gate, now)
	}
	// Which specs run was decided before the first gate. An edit since then
	// may need others, so the run doesn't cover what the plan says.
	if gate == "e2e" && key != gateKey(gate, r.plan.tools, r.plan.files) {
		r.note("the code changed before e2e ran; its result is not recorded")
		if err != nil {
			r.note("could not drop the earlier e2e passes: %v", err)
		}
		return
	}
	switch {
	case res.err == nil:
		err = savePass(r.dir, gatePass{Gate: gate, Key: key, Tree: now.tree, Base: now.base, Cover: r.covers[gate], At: time.Now().UTC()})
		if err == nil && gate == "e2e" {
			err = removeRetry(failedE2EFile(r.root))
		}
	case gate == "e2e":
		if specs := failedSpecs(res.failures); len(specs) > 0 {
			err = errors.Join(err, saveJSON(failedE2EFile(r.root), failedE2E{Version: passVersion, Tree: now.tree, Base: now.base, Tools: now.tools,
				Cover: r.covers[gate], Failed: specs, At: time.Now().UTC()}, false))
		}
	}
	if err != nil {
		r.note("could not record the %s result: %v", gate, err)
	}
}

// failedSpecs is the spec files of a finished run's failures; nil when one
// isn't a test's (the run itself broke), as then not every test ran.
func failedSpecs(failures []failure) []string {
	var specs []string
	for _, f := range failures {
		if f.spec == "" {
			return nil
		}
		specs = append(specs, f.spec)
	}
	return sortedSet(specs)
}
