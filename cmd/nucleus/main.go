// Command nucleus is the single Nucleus binary: `serve` and `version`.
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
	nethttp "net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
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
  serve     run the server
  version   print the version
`)
}

type config struct {
	dataDir     string
	listen      string
	memoryLimit string
	// rootPassword is NUCLEUS_ROOT_PASSWORD (environment only, never a flag).
	rootPassword string
}

func parseServe(args []string, stderr io.Writer) (config, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var c config
	fs.StringVar(&c.dataDir, "data", envOr("NUCLEUS_DATA_DIR", "data"), "data directory (env NUCLEUS_DATA_DIR)")
	fs.StringVar(&c.listen, "listen", envOr("NUCLEUS_LISTEN", "127.0.0.1:7070"), "HTTP listen address (env NUCLEUS_LISTEN)")
	fs.StringVar(&c.memoryLimit, "memory-limit", os.Getenv("NUCLEUS_MEMORY_LIMIT"),
		"soft memory limit, e.g. 512MiB; sets GOMEMLIMIT (env NUCLEUS_MEMORY_LIMIT)")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("serve: unexpected arguments %q", fs.Args())
	}
	c.rootPassword = os.Getenv("NUCLEUS_ROOT_PASSWORD")
	return c, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func serve(args []string, stdout, stderr io.Writer) error {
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

	// AD-2: an org file without a registry row is a create that crashed
	// between its two steps; move it aside before anything else runs.
	moved, err := store.QuarantineOrphans(ctx)
	if err != nil {
		return fmt.Errorf("reconcile org files: %w", err)
	}
	for _, id := range moved {
		log.Warn("quarantined org file without a registry row", slog.String("org_id", id))
	}

	d := pipeline.New(store, pipeline.Hooks{Auditor: sqlite.AuditHook{}}, log)
	orgStore := sqlite.NewOrgStore(store)
	token, err := org.PrepareRoot(ctx, d, orgStore, cfg.rootPassword, log)
	// The root password is not kept in the environment once used.
	_ = os.Unsetenv("NUCLEUS_ROOT_PASSWORD")
	cfg.rootPassword = ""
	if err != nil {
		return err
	}
	if n, err := store.DeleteExpiredSessions(ctx, time.Now()); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	} else if n > 0 {
		log.Info("deleted expired sessions", slog.Int64("count", n))
	}

	sinkCtx, stopSink := context.WithCancel(context.Background())
	sink := sideeffect.New(store, log)
	sinkDone := make(chan struct{})
	go func() { defer close(sinkDone); sink.Run(sinkCtx) }()
	defer func() { stopSink(); <-sinkDone }()

	ln, err := net.Listen("tcp", cfg.listen)
	if err != nil {
		return err
	}
	srv := &nethttp.Server{
		Handler: httpadapter.New(httpadapter.Config{
			Logger: log, Dispatcher: d, Org: org.NewReader(orgStore), Seen: sink,
			KB:     kb.NewReader(sqlite.NewKBStore(store)),
			Issues: issues.NewReader(sqlite.NewIssuesStore(store)),
			Links:  links.NewReader(sqlite.NewLinksStore(store)),
		}),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	log.Info("serving",
		slog.String("version", version),
		slog.String("addr", ln.Addr().String()),
		slog.String("data", store.Dir()),
		slog.Int64("memory_limit", debug.SetMemoryLimit(-1)),
	)
	if token != "" {
		// Printed once, outside the JSON log, and kept in memory only (AD-33).
		fmt.Fprintf(stdout, "Root setup required. Open the app and paste this one-time setup token:\nNUCLEUS_SETUP_TOKEN=%s\n", token)
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// Restore default signal handling: a second signal exits immediately.
	stop()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
		return err
	}
	return nil
}

// lockDataDir takes an exclusive lock on data/.lock so only one process
// (serve, or later restore) owns the data directory (AD-21).
func lockDataDir(dir string) (func(), error) {
	path := filepath.Join(dir, ".lock")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%s is held by another nucleus process", path)
	}
	_ = f.Truncate(0)
	_, _ = f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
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
