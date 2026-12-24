package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	stdlog "log"
	"log/slog"
	"net"
	nethttp "net/http"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/acme/autocert"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// endpoint is one listener and the server that serves it.
type endpoint struct {
	srv *nethttp.Server
	ln  net.Listener
	tls bool
}

func newServer(h nethttp.Handler, log *slog.Logger) *nethttp.Server {
	return &nethttp.Server{
		Handler:           bodyReadDeadline(h, 30*time.Second),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          stdlog.New(serverErrors{log}, "", 0),
	}
}

// bodyReadDeadline bounds the time to read a request body without setting a
// response write deadline: MCP may continue streaming after its body is read.
func bodyReadDeadline(next nethttp.Handler, timeout time.Duration) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.Body == nil || r.Body == nethttp.NoBody {
			next.ServeHTTP(w, r)
			return
		}
		controller := nethttp.NewResponseController(w)
		if err := controller.SetReadDeadline(time.Now().Add(timeout)); err == nil {
			r.Body = &deadlineBody{ReadCloser: r.Body, controller: controller}
		}
		next.ServeHTTP(w, r)
	})
}

type deadlineBody struct {
	io.ReadCloser
	controller *nethttp.ResponseController
}

func (b *deadlineBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		_ = b.controller.SetReadDeadline(time.Time{})
	}
	return n, err
}

// serverErrors logs net/http's server errors at warn, except refused TLS
// handshakes (scanners, no or another SNI, old TLS), which a public :443
// sees constantly: those go to debug.
type serverErrors struct{ log *slog.Logger }

func (e serverErrors) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	level := slog.LevelWarn
	if strings.HasPrefix(msg, "http: TLS handshake error") {
		level = slog.LevelDebug
	}
	e.log.Log(context.Background(), level, msg)
	return len(p), nil
}

// plainEndpoints is serve without a domain: plain HTTP on the (loopback)
// listen address.
func plainEndpoints(cfg config, h nethttp.Handler, log *slog.Logger) ([]endpoint, error) {
	ln, err := net.Listen("tcp", cfg.listen)
	if err != nil {
		return nil, err
	}
	return []endpoint{{srv: newServer(h, log), ln: ln}}, nil
}

// domainEndpoints is serve with a domain (FR-2, NFR-8): HTTPS on
// cfg.httpsListen with certificates for that one name from Let's Encrypt,
// cached under data/certs and renewed in the background, and cfg.httpListen
// answering ACME HTTP-01 challenges and redirecting everything else to
// https://<domain>. The only outbound calls are ACME's (AD-35); no email is
// registered. The first endpoint is the HTTPS one.
func domainEndpoints(cfg config, h nethttp.Handler, log *slog.Logger) ([]endpoint, *autocert.Manager, error) {
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(cfg.domain),
		Cache:      certCache{autocert.DirCache(filepath.Join(cfg.dataDir, "certs"))},
	}
	tlsCfg := m.TLSConfig()
	tlsCfg.MinVersion = tls.VersionTLS12
	secure := newServer(h, log)
	secure.TLSConfig = tlsCfg
	redirect := newServer(httpadapter.SecurityHeaders(m.HTTPHandler(redirectTo(cfg.domain))), log)
	// :80 only answers short requests. (No WriteTimeout on :443: /mcp streams.)
	redirect.ReadTimeout = 10 * time.Second
	redirect.WriteTimeout = 10 * time.Second

	sln, err := net.Listen("tcp", cfg.httpsListen)
	if err != nil {
		return nil, nil, err
	}
	pln, err := net.Listen("tcp", cfg.httpListen)
	if err != nil {
		_ = sln.Close()
		return nil, nil, err
	}
	return []endpoint{{srv: secure, ln: sln, tls: true}, {srv: redirect, ln: pln}}, m, nil
}

// certCache is autocert's folder cache, with the folder that will hold the
// private keys created for the server's account only on Windows too.
type certCache struct{ autocert.DirCache }

func (c certCache) Put(ctx context.Context, name string, data []byte) error {
	if err := private.MkdirAll(string(c.DirCache), 0o700); err != nil {
		return err
	}
	return c.DirCache.Put(ctx, name, data)
}

// redirectTo sends every request to the same path and query on
// https://<domain>. The target is the configured name, never the request's
// Host header.
func redirectTo(domain string) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		nethttp.Redirect(w, r, "https://"+domain+r.URL.RequestURI(), nethttp.StatusPermanentRedirect)
	})
}

// serveAll serves every endpoint until one fails or ctx is done, then shuts
// them all down gracefully. stopSignals restores default signal handling so
// a second signal exits at once.
func serveAll(ctx context.Context, eps []endpoint, stopSignals func(), log *slog.Logger) error {
	errc := make(chan error, len(eps))
	for _, ep := range eps {
		go func() {
			if ep.tls {
				// Certificates come from TLSConfig.GetCertificate.
				errc <- ep.srv.ServeTLS(ep.ln, "", "")
			} else {
				errc <- ep.srv.Serve(ep.ln)
			}
		}()
	}
	var first error
	pending := len(eps)
	select {
	case first = <-errc:
		pending--
	case <-ctx.Done():
	}
	stopSignals()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var errs []error
	if first != nil && !errors.Is(first, nethttp.ErrServerClosed) {
		errs = append(errs, first)
	}
	for _, ep := range eps {
		if err := ep.srv.Shutdown(shutdownCtx); err != nil {
			errs = append(errs, err)
		}
	}
	for ; pending > 0; pending-- {
		if err := <-errc; err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
