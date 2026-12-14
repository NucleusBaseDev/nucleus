// Command nucleus is the single Nucleus binary: `serve`, `backup`,
// `restore` and `version`.
// Domain modules are imported here (blank where nothing else is used) so
// their init registers commands.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	mcpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/mcp"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/jobs"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/search"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/sideeffect"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// version is stamped by `make build` from the git tag.
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, version)
		return 0
	case "serve":
		if err := serve(args[1:], stdout, stderr); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintln(stderr, "nucleus:", err)
			return 1
		}
		return 0
	case "unlock-signin":
		if err := unlockSignIn(args[1:], stdout, stderr); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintln(stderr, "nucleus:", err)
			return 1
		}
		return 0
	case "backup", "restore":
		f := backup
		if args[0] == "restore" {
			f = restore
		}
		if err := f(args[1:], stdout, stderr); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintln(stderr, "nucleus:", err)
			return 1
		}
		return 0
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "nucleus: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage: nucleus <command> [flags]

Commands:
  serve                          run the server
  backup [--data DIR] --out DIR  write a backup set into a new DIR/<date-time> folder
  restore [--data DIR] SET       restore a backup set into an empty data folder
  unlock-signin [--data DIR] USERNAME  clear one username lock on the running server
  version                        print the version
`)
}

type config struct {
	dataDir string
	// listen is the plain-HTTP address, used only without a domain.
	listen string
	// domain switches serve to HTTPS for that one name (FR-2), with
	// certificates from Let's Encrypt; httpsListen and httpListen are its
	// two addresses (:443 and :80 unless overridden, e.g. in tests).
	domain      string
	httpsListen string
	httpListen  string
	memoryLimit string
	// rootPassword is NUCLEUS_ROOT_PASSWORD (environment only, never a flag).
	rootPassword string
	// trustedProxies turns on the trusted-proxy mode (BEN-9): forwarded
	// client IP, scheme and host are honoured only from these networks.
	// nil (the default) is off.
	trustedProxies *httpadapter.TrustedProxies
}

func parseServe(args []string, stderr io.Writer) (config, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var c config
	fs.StringVar(&c.dataDir, "data", envOr("NUCLEUS_DATA_DIR", "data"), "data directory (env NUCLEUS_DATA_DIR)")
	fs.StringVar(&c.listen, "listen", envOr("NUCLEUS_LISTEN", "127.0.0.1:7070"), "HTTP listen address (env NUCLEUS_LISTEN)")
	fs.StringVar(&c.domain, "domain", os.Getenv("NUCLEUS_DOMAIN"),
		"serve HTTPS for this domain with Let's Encrypt certificates (env NUCLEUS_DOMAIN)")
	fs.StringVar(&c.httpsListen, "https-listen", envOr("NUCLEUS_HTTPS_LISTEN", ":443"),
		"HTTPS listen address with --domain (env NUCLEUS_HTTPS_LISTEN)")
	fs.StringVar(&c.httpListen, "http-listen", envOr("NUCLEUS_HTTP_LISTEN", ":80"),
		"ACME challenge and redirect address with --domain (env NUCLEUS_HTTP_LISTEN)")
	fs.StringVar(&c.memoryLimit, "memory-limit", os.Getenv("NUCLEUS_MEMORY_LIMIT"),
		"soft memory limit, e.g. 512MiB; sets GOMEMLIMIT (env NUCLEUS_MEMORY_LIMIT)")
	var proxies string
	fs.StringVar(&proxies, "trusted-proxies", os.Getenv("NUCLEUS_TRUSTED_PROXIES"),
		"comma-separated CIDRs of reverse proxies whose X-Forwarded-For, -Proto and -Host are honoured; "+
			"empty (default) honours none (env NUCLEUS_TRUSTED_PROXIES)")
	var retention string
	fs.StringVar(&retention, "version-retention", "",
		"legacy retention option (v1 accepts 72h only; env NUCLEUS_VERSION_RETENTION)")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	// The flag wins; the environment is read only when the flag is unset.
	source := "-version-retention"
	if retention == "" {
		retention, source = os.Getenv("NUCLEUS_VERSION_RETENTION"), "NUCLEUS_VERSION_RETENTION"
	}
	if retention != "" {
		d, err := time.ParseDuration(retention)
		if err != nil || d != settings.VersionRetentionDays*24*time.Hour {
			return c, fmt.Errorf("serve: %s: version retention is fixed at %d days in v1", source, settings.VersionRetentionDays)
		}
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("serve: unexpected arguments %q", fs.Args())
	}
	tp, err := httpadapter.ParseTrustedProxies(proxies)
	if err != nil {
		return c, fmt.Errorf("serve: %w", err)
	}
	c.trustedProxies = tp
	if c.domain != "" {
		d, err := normalizeDomain(c.domain)
		if err != nil {
			return c, err
		}
		c.domain = d
	} else if !isLoopback(c.listen) {
		// Plain HTTP only on this machine: anything reachable from elsewhere
		// is served over HTTPS (NFR-8).
		return c, fmt.Errorf("serve: %q is not a loopback address; plain HTTP is served only on loopback, "+
			"so set a domain (--domain or NUCLEUS_DOMAIN) to serve over HTTPS", c.listen)
	}
	c.rootPassword = os.Getenv("NUCLEUS_ROOT_PASSWORD")
	return c, nil
}

// normalizeDomain accepts one DNS name such as nucleus.example.com: no
// scheme, port, path or wildcard.
func normalizeDomain(s string) (string, error) {
	d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
	ok := strings.Contains(d, ".") && len(d) <= 253
	for _, label := range strings.Split(d, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			ok = false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				ok = false
			}
		}
	}
	if !ok {
		return "", fmt.Errorf("serve: domain %q is not a DNS name such as nucleus.example.com", s)
	}
	return d, nil
}

// isLoopback reports whether a listen address binds only to loopback.
func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func serve(args []string, stdout, stderr io.Writer) error {
	return serveWithHandlerHook(args, stdout, stderr, nil)
}

func serveWithHandlerHook(args []string, stdout, stderr io.Writer, hook func(http.Handler)) error {
	cfg, err := parseServe(args, stderr)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && len(groups) == 0 {
				a.Value = slog.TimeValue(a.Value.Time().UTC())
			}
			return a
		},
	}))

	if cfg.memoryLimit != "" {
		n, err := parseBytes(cfg.memoryLimit)
		if err != nil {
			return fmt.Errorf("memory limit: %w", err)
		}
		debug.SetMemoryLimit(n)
	}

	if err := os.MkdirAll(cfg.dataDir, 0o750); err != nil {
		return err
	}
	unlock, err := lockDataDir(cfg.dataDir)
	if err != nil {
		return err
	}
	defer unlock()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := sqlite.Open(ctx, cfg.dataDir, sqlite.Options{})
	if err != nil {
		return err
	}
	defer store.Close()
	epoch, restoredAt, err := store.DataEpoch(ctx)
	if err != nil {
		return fmt.Errorf("read data epoch: %w", err)
	}

	// AD-2: an org file without a registry row is a create that crashed
	// between its two steps; move it aside before anything else runs.
	moved, err := store.QuarantineOrphans(ctx)
	if err != nil {
		return fmt.Errorf("reconcile org files: %w", err)
	}
	for _, id := range moved {
		log.Warn("quarantined org file without a registry row", slog.String("org_id", id))
	}
	// AD-28: an organization trashed, restored or deleted whose file step
	// did not finish gets its file put where the registry says.
	fixed, err := store.ReconcileTrash(ctx)
	if err != nil {
		return fmt.Errorf("reconcile trashed org files: %w", err)
	}
	for _, id := range fixed {
		log.Warn("moved or deleted an org file to match the trash", slog.String("org_id", id))
	}

	settingsStore := sqlite.NewSettingsStore(store)
	cascade := settings.NewCascadeReader(settingsStore)
	// Org files derive the effective KB switch from instance settings too
	// (AD-6): bring them in step before serving.
	if err := settingsStore.ApplyInstanceSettings(ctx, log); err != nil {
		return fmt.Errorf("apply instance settings: %w", err)
	}
	live := sqlite.NewEventStore(store)
	d := pipeline.New(store, pipeline.Hooks{
		Outbox:  live,
		Guards:  []pipeline.Guard{kb.NonAIGuard{}},
		Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{},
		Committed: pipeline.Committers{settingsStore, sqlite.NewTrashFiles(store, log)},
	}, log)
	orgStore := sqlite.NewOrgStore(store)
	token, err := org.PrepareRoot(ctx, d, orgStore, cfg.rootPassword, log)
	// The root password is not kept in the environment once used.
	_ = os.Unsetenv("NUCLEUS_ROOT_PASSWORD")
	cfg.rootPassword = ""
	if err != nil {
		return err
	}
	// The one scheduler (AD-25): its jobs run once now, before serving,
	// then on their intervals.
	sched := jobs.New(log)
	registerJobs(sched, store, cascade, log)
	// A failing job is logged (by the scheduler) and retried on its
	// interval; it never stops the server.
	_ = sched.RunDue(ctx)
	jobsCtx, stopJobs := context.WithCancel(context.Background())
	jobsDone := make(chan struct{})
	go func() { defer close(jobsDone); sched.Run(jobsCtx) }()
	defer func() { stopJobs(); <-jobsDone }()

	sinkCtx, stopSink := context.WithCancel(context.Background())
	sink := sideeffect.New(store, log)
	sinkDone := make(chan struct{})
	go func() { defer close(sinkDone); sink.Run(sinkCtx) }()
	defer func() { stopSink(); <-sinkDone }()

	orgReader := org.NewReader(orgStore)
	issuesReader := issues.NewReader(sqlite.NewIssuesStore(store), settings.NewReader(settingsStore))
	kbReader := kb.NewReader(sqlite.NewKBStore(store))
	linksReader := links.NewReader(sqlite.NewLinksStore(store))
	searchReader := search.NewReader(sqlite.NewSearchStore(store))
	limit := httpadapter.NewSignInLimiter()
	control, err := startControl(cfg.dataDir, d, limit, log)
	if err != nil {
		log.Warn("local sign-in recovery unavailable", slog.String("error", err.Error()))
	} else {
		defer control.Close()
	}
	historyReader := history.NewReader(sqlite.NewHistoryStore(store))
	filesStore := sqlite.NewFilesStore(store)
	filesReader := files.NewReader(filesStore)
	uploader := files.NewUploader(filesStore, filesStore, cascade)
	backups := &backupService{ctx: ctx, log: log, data: store.Dir(), parent: backupParent(store.Dir()), upload: uploadS3Backup}
	defer func() { stop(); backups.wait() }()
	handler := httpadapter.New(httpadapter.Config{
		Backup:  backups,
		Version: version, DataEpoch: epoch, Restored: !restoredAt.IsZero(),
		SignInLimiter: limit,
		Logger:        log, Dispatcher: d, Org: orgReader, Seen: sink,
		KB:          kbReader,
		Issues:      issuesReader,
		Links:       linksReader,
		Search:      searchReader,
		History:     historyReader,
		Events:      live,
		Shutdown:    ctx.Done(),
		Settings:    settings.NewReader(settingsStore),
		Cascade:     cascade,
		ThemeAssets: settings.NewThemeAssets(settingsStore, cascade),
		Files:       filesReader,
		Uploader:    uploader,
		MCP: mcpadapter.New(mcpadapter.Config{
			Logger: log, Dispatcher: d, Org: orgReader, KB: kbReader, Issues: issuesReader, Links: linksReader, Search: searchReader,
			History: historyReader, Settings: cascade, Uploader: uploader, Used: sink, Version: version,
			Origin: httpadapter.RequestOrigin,
		}),
		TrustedProxies: cfg.trustedProxies,
	})
	if hook != nil {
		hook(handler)
	}
	var eps []endpoint
	attrs := []any{slog.String("version", version)}
	if cfg.trustedProxies != nil {
		attrs = append(attrs, slog.String("trusted_proxies", cfg.trustedProxies.String()))
	}
	if cfg.domain != "" {
		eps, _, err = domainEndpoints(cfg, handler, log)
		if err != nil {
			return err
		}
		attrs = append(attrs,
			slog.String("domain", cfg.domain),
			slog.String("addr", eps[0].ln.Addr().String()),
			slog.String("http_addr", eps[1].ln.Addr().String()))
	} else {
		eps, err = plainEndpoints(cfg, handler, log)
		if err != nil {
			return err
		}
		attrs = append(attrs, slog.String("addr", eps[0].ln.Addr().String()))
	}
	attrs = append(attrs,
		slog.String("data", store.Dir()),
		slog.Int64("memory_limit", debug.SetMemoryLimit(-1)),
	)
	log.Info("serving", attrs...)
	if token != "" {
		// Printed once, outside the JSON log, and kept in memory only (AD-33).
		fmt.Fprintf(stdout, "Root setup required. Open the app and paste this one-time setup token:\nNUCLEUS_SETUP_TOKEN=%s\n", token)
	}
	return serveAll(ctx, eps, stop, log)
}

// Retention of idempotency results (AD-13).
const commandResultRetention = 7 * 24 * time.Hour

// fileCleanupGrace is how long a file stays after nothing refers to it
// any more (AD-20).
const fileCleanupGrace = 24 * time.Hour

// registerJobs registers the pruning jobs: versions past retention, old
// command results and expired sessions, and the attachment cleanup, hourly.
// Each is idempotent.
func registerJobs(s *jobs.Scheduler, store *sqlite.Manager, cascade *settings.CascadeReader, log *slog.Logger) {
	count := func(what string, n int64) {
		if n > 0 {
			log.Info("pruned", slog.String("what", what), slog.Int64("count", n))
		}
	}
	s.Register(jobs.Job{Name: "prune_versions", Every: time.Hour, Run: func(ctx context.Context, now time.Time) error {
		policy, err := cascade.Resolve(ctx, settings.KeyVersionRetention, settings.Scope{})
		if err != nil {
			return err
		}
		retention, err := settings.VersionRetention(policy)
		if err != nil {
			return err
		}
		n, err := store.PruneVersions(ctx, now.Add(-retention))
		count("versions", n)
		return err
	}})
	s.Register(jobs.Job{Name: "prune_command_results", Every: time.Hour, Run: func(ctx context.Context, now time.Time) error {
		n, err := store.PruneCommandResults(ctx, now.Add(-commandResultRetention))
		count("command_results", n)
		return err
	}})
	s.Register(jobs.Job{Name: "cleanup_files", Every: time.Hour, Run: func(ctx context.Context, now time.Time) error {
		n, err := store.CleanupFiles(ctx, now, fileCleanupGrace)
		count("files", n)
		return err
	}})
	s.Register(jobs.Job{Name: "prune_sessions", Every: time.Hour, Run: func(ctx context.Context, now time.Time) error {
		n, err := store.DeleteExpiredSessions(ctx, now)
		count("sessions", n)
		return err
	}})
}

// lockDataDir takes an exclusive lock on data/.lock so only one process
// (serve or restore) owns the data directory (AD-21).
func lockDataDir(dir string) (func(), error) {
	path := filepath.Join(dir, ".lock")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%s is held by %s", path, lockHolder(path))
	}
	_ = f.Truncate(0)
	_, _ = f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

// backup runs `nucleus backup [--data DIR] --out PARENT`: an online,
// consistent backup set, taken whether serve is running or not. It never
// takes data/.lock and prints the set's path.
func backup(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dataDir := fs.String("data", envOr("NUCLEUS_DATA_DIR", "data"), "data directory (env NUCLEUS_DATA_DIR)")
	out := fs.String("out", "", "folder to create the backup set in (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("backup: unexpected arguments %q", fs.Args())
	}
	if *out == "" {
		return errors.New("backup: --out is required")
	}
	if err := checkOwner(*dataDir); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	set, err := sqlite.Backup(ctx, *dataDir, *out, version, time.Now())
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, set)
	return nil
}

// checkOwner refuses a backup run by another user than the data folder's
// owner: reading a WAL file can create its -wal and -shm side files, and
// ones owned by root would stop serve from opening it.
func checkOwner(dataDir string) error {
	st, err := os.Stat(dataDir)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Getuid() {
		return fmt.Errorf("backup: run as the owner of %s (uid %d), for example with sudo -u nucleus", dataDir, sys.Uid)
	}
	return nil
}

// restore runs `nucleus restore [--data DIR] SET`: it takes data/.lock, so
// it refuses while serve runs, and restores SET into the empty data folder.
func restore(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dataDir := fs.String("data", envOr("NUCLEUS_DATA_DIR", "data"), "data directory (env NUCLEUS_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	// Flags may also follow the set.
	set := fs.Arg(0)
	if set != "" {
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return err
		}
	}
	if set == "" {
		return errors.New("restore: the backup set folder is required: nucleus restore [--data DIR] SET")
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("restore: unexpected arguments %q", fs.Args())
	}
	// A running serve is named first; a used folder is refused next. Both
	// checks only read, so a refused folder (and its .lock) is unchanged.
	// Restore checks the folder again under the lock.
	if held, holder := lockHeld(*dataDir); held {
		return fmt.Errorf("restore: %s is held by %s; stop it first", filepath.Join(*dataDir, ".lock"), holder)
	}
	if entries, err := os.ReadDir(*dataDir); err == nil {
		for _, e := range entries {
			if e.Name() != ".lock" {
				return fmt.Errorf("restore: the data folder %s is not empty (it holds %s); restore into an empty folder", *dataDir, e.Name())
			}
		}
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	unlock, err := lockDataDir(*dataDir)
	if err != nil {
		return fmt.Errorf("restore: %w; stop it first", err)
	}
	defer unlock()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := sqlite.Restore(ctx, set, *dataDir); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "restored %s into %s\n", set, *dataDir)
	return nil
}

// lockHolder names the process holding a .lock from the pid it wrote.
func lockHolder(path string) string {
	if b, err := os.ReadFile(path); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
			return fmt.Sprintf("another nucleus process (pid %d)", pid)
		}
	}
	return "another nucleus process"
}

// lockHeld reports whether another process holds dir/.lock, without
// creating or writing it: a shared lock is refused while serve holds the
// exclusive one.
func lockHeld(dir string) (bool, string) {
	path := filepath.Join(dir, ".lock")
	f, err := os.Open(path)
	if err != nil {
		return false, ""
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return true, lockHolder(path)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false, ""
}

// parseBytes parses sizes such as 536870912, 512MiB, 1GiB, 512MB.
func parseBytes(s string) (int64, error) {
	s = strings.TrimSpace(s)
	units := []struct {
		suffix string
		mult   int64
	}{
		{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30}, {"TiB", 1 << 40},
		{"KB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"TB", 1e12},
		{"B", 1},
	}
	mult := int64(1)
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			s, mult = strings.TrimSpace(strings.TrimSuffix(s, u.suffix)), u.mult
			break
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	return n * mult, nil
}
