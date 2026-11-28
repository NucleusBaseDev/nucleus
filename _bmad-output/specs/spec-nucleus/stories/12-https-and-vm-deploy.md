---
title: 'HTTPS and VM deploy'
type: 'feature'
created: '2026-11-28'
status: 'done'
baseline_commit: '34522eb7f0d4b8838dc001b5fbe20545d648459e'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** v0 runs only on localhost HTTP, so the owner cannot use it from anywhere else, and Claude custom connectors, Cursor and Codex cannot reach `/mcp` (FR-2, AD-33, CAP-14).

**Approach:** `nucleus serve --domain <name>` serves HTTPS itself on :443, with Let's Encrypt certificates obtained and renewed by `autocert`, and :80 answers ACME challenges and redirects to HTTPS. The HTTP adapter adds the AD-33 security headers. The repo gets a systemd unit and a deploy script, and v0 runs on the owner's production VM.

## Boundaries & Constraints

**Always:**
- **Serve modes** (FR-2, NFR-8):
  - **With a domain** (`--domain`, env `NUCLEUS_DOMAIN`): HTTPS on :443 with TLS 1.2 or later and certificates for that one name only (`autocert.HostWhitelist`), cached under `data/certs/`. :80 serves only ACME HTTP-01 challenges and a redirect of everything else to `https://<domain>`. Certificates renew without a restart. The listen addresses can be overridden for tests.
  - **Without a domain:** plain HTTP on the `--listen` address, as today. Startup refuses a listen address that is not loopback.
  - **Outbound calls:** ACME only (AD-35). No email address is registered with Let's Encrypt.
- **Security headers** (AD-33), on every response:
  - `Strict-Transport-Security: max-age=31536000` whenever the request came over TLS.
  - A `Content-Security-Policy` limiting scripts, styles, fonts and connections to `'self'`, with `img-src 'self' data: blob: https:`, `frame-src` only the video hosts the editor embeds (AD-35), `object-src 'none'`, `base-uri 'none'` and `frame-ancestors 'none'`.
  - `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`.
  - The web app and every existing Playwright spec run with no CSP violation.
- **Production host** (from the owner, 2026-11-28; access details are never stored in the repo):
  - The VM "NUCLEUS PROD", rebuilt by the owner on 2026-11-28 at the same address: Oracle Linux 9.7 Minimal x86_64, about 950 MB of RAM, no swap, SELinux disabled, firewalld.
  - A 1 GB swap file is added, since the host has none.
  - A dedicated `nucleus` system user, binary at `/usr/local/bin/nucleus`, data in `/var/lib/nucleus` (systemd `StateDirectory`).
  - Port binding via `AmbientCapabilities=CAP_NET_BIND_SERVICE` only, with systemd hardening (`NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`), `Restart=on-failure`, logs to journald, and a memory limit suited to the host.
  - firewalld opens http and https. SELinux stays disabled (owner decision, 2026-11-28).
  - The binary is cross-compiled locally (`linux/amd64`, `CGO_ENABLED=0`) and copied over: nothing is built on the VM.
- **Decisions (owner, 2026-11-28):**
  - **DNS only:** the owner switches the Cloudflare record to "DNS only", so the domain points straight at the VM and Nucleus terminates TLS. No reverse-proxy support (deferred work stands).
  - **Root setup:** the service starts with setup pending, and the owner claims root with the one-time setup token from the journal. No password passes through the agent.
  - **Backups:** the owner backs up the data folder manually; no Oracle volume backups. The README gives a consistent manual procedure (stop the service, copy `/var/lib/nucleus`, start it), since copying live SQLite files can give a torn copy.
  - **Network:** the owner has switched the record to DNS only and opened TCP 80 and 443 in Oracle.
- **Deploy script:** takes the SSH target and domain as arguments or environment, never from the repo. It builds, copies, installs, restarts and checks `/healthz`, and is safe to run again for updates.

**Never:** No SELinux changes, no reverse-proxy or Cloudflare-proxy support, no staging environment (spine), no backup or restore commands (later story), no other DNS names, and no changes to the owner's DNS or Oracle network rules: those are the owner's to make.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| HTTPS | `--domain d`, certificate available | :443 serves the app over TLS with HSTS and CSP | N/A |
| HTTP to domain | `http://d/x` | 308 to `https://d/x` (path and query kept) | N/A |
| ACME challenge | `http://d/.well-known/acme-challenge/<t>` | answered by autocert, not redirected | N/A |
| Other host name | TLS handshake for another SNI | refused, no certificate requested | N/A |
| No domain, loopback | `--listen 127.0.0.1:7070` | plain HTTP as today | N/A |
| No domain, public | `--listen 0.0.0.0:7070` | `serve` exits with an error before serving | message says to set a domain |
| Headers | any response | CSP, nosniff, Referrer-Policy; HSTS only over TLS | N/A |
| Cookies over TLS | sign-in on https | session cookie `Secure` | N/A |
| Restart | service restarts | cached certificate reused, no new ACME order | N/A |

</frozen-after-approval>

## Code Map

- `cmd/nucleus/main.go` -- `config`/`parseServe` (flags with env fallbacks, `envOr`), `serve` (one `net.Listen` at :213, one `nethttp.Server` at :221, graceful `Shutdown`). Add the domain mode: two servers (:443 TLS with `autocert.Manager.TLSConfig()`, :80 with `m.HTTPHandler(redirect)`), both shut down on signal. The setup token is printed to stdout (:245), so it lands in the journal.
- `cmd/nucleus/main_test.go` -- existing `parseServe` tests; extend for `--domain` and the loopback rule.
- `golang.org/x/crypto/acme/autocert` -- already a dependency (`golang.org/x/crypto v0.59.0`); `DirCache(data/certs)`, `HostWhitelist`.
- `internal/adapter/http/server.go` -- `New` wraps `recoverPanics(log, requestID(h))` at :108: add a headers middleware there (static files and errors included). `spa` sets Cache-Control only.
- `internal/adapter/http/api.go` -- cookies already set `Secure: r.TLS != nil`; `internal/adapter/mcp/auth.go` `ownOrigin` already expects `https` over TLS. Do not change either.
- `web/src/editor/schema/model.ts` `isVideoURL`, `media.ts` -- the embed hosts the CSP `frame-src` must allow.
- `web/e2e/` -- add a check that no page logs a CSP violation (`securitypolicyviolation` events) in the existing flows.
- `deploy/` (new) -- `nucleus.service`, `deploy.sh`, a short `README` section.
- Prod VM facts are in the Boundaries; host, user and key path are given to the implementer out of band, never written to the repo.

## Tasks & Acceptance

**Execution:**
- [x] `cmd/nucleus/main.go` (+ tests) -- `--domain`, the :443/:80 servers with autocert, overridable listen addresses, the loopback-only rule without a domain, `data/certs/`.
- [x] `internal/adapter/http/server.go` (+ tests) -- security headers; HSTS only over TLS.
- [x] Go tests -- every matrix row: TLS serving with a test certificate source, the redirect and ACME path, SNI refusal, headers, the loopback refusal.
- [x] `web/e2e` -- no CSP violation in the existing specs on desktop and phone-touch.
- [x] `deploy/nucleus.service`, `deploy/deploy.sh`, `README.md` -- unit, idempotent deploy script, "Run in production" section (owner steps: DNS only, ports 80 and 443 open, setup token command).
- [x] VM -- create the user and directories, open firewalld, install the unit and binary, add the swap file, start the service, confirm `/healthz` locally on the VM and that :80 and :443 listen. Record in Implementation Notes what the owner must still change.

**Acceptance Criteria:**
- Given the owner has switched DNS to the VM and opened ports 80 and 443, when `https://nucleus.blackcrow.space` is opened, then it serves the app with a valid Let's Encrypt certificate and the setup screen (manual check, recorded in Implementation Notes).
- Given the service is running, when the VM reboots, then Nucleus starts again by itself and keeps its data and certificate.
- Given Claude Code with a token, when it connects to `https://nucleus.blackcrow.space/mcp`, then `org_list` works (manual check, once root is set up).

## Design Notes

- `autocert` answers TLS-ALPN-01 on :443 and HTTP-01 through `HTTPHandler` on :80; either works with the ports open. A failed issuance is retried by `autocert` on later handshakes, so the service can start before DNS is switched.
- Memory: set `NUCLEUS_MEMORY_LIMIT` in the unit to about 600MiB on this host.
- Redirect target uses the configured domain, never the request's Host header.

## Verification

**Commands:**
- `make lint && make test` -- expected: clean
- `make build && make e2e` -- expected: all specs pass on desktop and phone-touch

**Manual checks:**
- On the VM: `systemctl status nucleus` active, `curl -sf http://127.0.0.1/healthz` blocked by the redirect (expected 308), `ss -tlnp` shows :80 and :443 owned by nucleus, swap active.
- From outside, after the owner's DNS and network changes: certificate valid for the domain, HTTP redirects, setup screen loads, `/mcp` answers 401 without a token.

## Implementation Notes

- **Serve modes:** `--domain`/`NUCLEUS_DOMAIN` (normalized, one DNS name), `--https-listen`/`NUCLEUS_HTTPS_LISTEN` (`:443`) and `--http-listen`/`NUCLEUS_HTTP_LISTEN` (`:80`) for overrides. Servers live in `cmd/nucleus/listen.go` (`plainEndpoints`, `domainEndpoints`, `serveAll`). Without a domain, `parseServe` refuses a non-loopback `--listen` before anything is opened. With a domain, `--listen` is ignored.
- **Headers:** `httpadapter.SecurityHeaders` wraps the whole handler (and the :80 redirect server), so static files, errors and panics carry them.
- **CSP fixes in the web app:** Tiptap's injected `<style>` is off (`injectCSS: false`), with its base rules copied to `editor.css`. Radix's scroll lock (`react-style-singleton`) is aliased in `vite.config.ts` to `web/src/ui/cspStyleSingleton.ts`, which adopts a constructed stylesheet instead of a `<style>` tag. The image node's `renderHTML` puts a non-https src (`nucleus://file/...`) in `data-src`, because ProseMirror sometimes renders the fallback DOM without the React node view (seen when `/o/<org>` redirects to a page with an uploaded image) and the browser then tried to load it.
- **e2e:** `web/e2e/test.ts` is the `test` every spec now uses. An auto fixture fails a test on any `securitypolicyviolation` event or CSP console error. A throwaway probe confirmed it catches an injected `<style>`.
- **Tests:** a cached self-signed certificate in `data/certs/` in autocert's format, plus an ACME directory stub that counts calls, cover TLS serving (TLS 1.2+, HSTS), TLS 1.1 refusal, SNI refusal (no ACME call, nothing cached), the 308 redirect (path and query kept, configured domain even for another Host), the ACME challenge path (404, not redirected), and reuse of the cached certificate. `api_test` covers the `Secure` cookie and HSTS over TLS.
- **Verification:** `make lint`, `make test`, `make build`, `make e2e` (176 passed, desktop and phone-touch) all clean.
- **VM (2026-11-28):** deployed with `deploy/deploy.sh`, then run a second time to confirm it is idempotent. Service active and enabled, runs as `nucleus` with `CAP_NET_BIND_SERVICE` only, MemoryMax 800M, GOMEMLIMIT 600MiB, RSS about 58 MB. :80 and :443 are owned by nucleus, the 1 GB swap is active and in fstab, and firewalld has http and https. On the VM, `curl http://127.0.0.1/healthz` returns 308. From outside: Let's Encrypt certificate (issuer YE1) for `nucleus.blackcrow.space`, HTTP redirects with 308, the app serves the setup screen (`setupRequired: true`), another SNI is refused, and TLS 1.1 is refused. After a service restart and a full VM reboot, the service came back by itself and reused the cached certificate (file unchanged).
- **Still for the owner:** claim root with the token from `sudo journalctl -u nucleus | grep NUCLEUS_SETUP_TOKEN | tail -1` (each restart before setup prints a new one). Then make a token and check `org_list` from Claude Code at `https://nucleus.blackcrow.space/mcp`. Until root is set up, `/mcp` answers 503 `unavailable` (setup gate), not 401. The deployed build is stamped `34522eb-dirty` (uncommitted tree), so redeploy after the commit for a clean version.
- **Owner checks (2026-11-28):** the owner claimed root on `https://nucleus.blackcrow.space` and confirmed `/mcp` with an access token from Claude Code, closing the two manual acceptance criteria.

## Spec Change Log

## Review Triage Log

| # | Layer | Finding | Verdict | Evidence | Route |
|---|---|---|---|---|---|
| 1 | blind, edge | `deploy.sh` overwrites the whole `nucleus.env` and makes it 0644 | medium | The `printf >"$env_file"` replaces every line whenever the domain line differs. | patch |
| 2 | edge | Empty `ssh_opts` array aborts under `set -u` on bash < 4.4 | medium | macOS stock bash is 3.2; `"${a[@]}"` of an empty array is unbound there. | patch |
| 3 | blind, edge | Public servers have only `ReadHeaderTimeout` | medium | `newServer` sets no read or write timeout. :80 gets timeouts. The :443 part is deferred: a WriteTimeout or ReadTimeout would cut `/mcp` streams. | patch (:80), defer (:443) |
| 4 | blind, edge | Refused handshakes flood the journal at Warn | low | `net/http` `server.go:2009` logs every TLS handshake error to `ErrorLog`; scanners hit public :443 daily. | patch |
| 5 | blind | CSP lacks `form-action` | low | `form-action` does not fall back to `default-src`. | patch |
| 6 | blind | Backup tar is world-readable but holds cert keys and data | medium | `sudo tar -czf` under umask 022 gives 0644. | patch |
| 7 | blind | Renewal failures are silent | medium | autocert does not log renewal errors and no ACME email is registered. | patch (README check) |
| 8 | verification-gap | TLS 1.1 refusal test never reaches the server | medium | Pre-verified: the client without MinVersion refuses locally. | patch |
| 9 | blind | No-SNI handshake untested | low | `TestDomainRefusesOtherNames` loops only named SNIs. | patch |
| 10 | blind | Redundant `== 308 \|\| != 404` condition | low | Reduces to `!= 404`. | patch |
| 11 | verification-gap | `serveAll` failure path untested | medium | Pre-verified: no test makes an endpoint fail; exit code drives `Restart=on-failure`. | patch |
| 12 | verification-gap, blind | `cspStyleSingleton` reference counting untested | medium | Pre-verified: no unit test; e2e checks only for violations. | patch |
| 13 | verification-gap, blind | Image `data-src` round trip untested | medium | Pre-verified: no test covers render or parse of the split. | patch |
| 14 | verification-gap | CSP `frame-src` and `videoTarget` hosts pinned independently | medium (unverified drift) | Lists match today; closing it needs a cross-language fixture or a networked e2e. | defer |
| 15 | blind | Spec contradicts itself on backups | n/a | Fix edits this build's spec. | reject |
| 16 | blind | "Restart" test does not restart a process | false | Restart state is only the DirCache file; the test seeds that file in autocert's format and proves no ACME call. The real restart and reboot were checked on the VM. | reject |
| 17 | blind | Scroll-lock fallback silent when `adoptedStyleSheets` is missing | low | Supported in all current browsers; fix adds logging branches. | reject |
| 18 | blind | `deploy.sh` deploys a dirty tree | low | Needs a new flag; the owner redeploys after commit. | reject |
| 19 | blind, edge | `$stage` left on the VM when a deploy fails | low | Only on failed deploys; fix adds a trap. | reject |
| 20 | blind | More systemd hardening possible | false | No named harm; the spec's hardening list is met. | reject |
| 21 | blind | Loopback-only rule breaks `0.0.0.0` listeners | false | Required by the frozen intent. | reject |
| 22 | edge | Interrupted `dd` leaves an unformatted `/swapfile` | low | Needs an interrupted first run; fix adds a guard. | reject |
| 23 | edge | Existing swap elsewhere still gets `/swapfile` | low | The VM has none; fix adds a guard. | reject |
| 24 | edge | IP literal accepted as `--domain` | low | Owner configures one DNS name; fix adds a guard. | reject |
| 25 | edge | `localhost` mapped to a public IP | low | Pathological hosts file; fix adds resolution logic. | reject |
| 26 | edge | `OPTIONS *` gives a malformed Location | low | Harmless on a redirect-only port; fix adds a branch. | reject |
| 27 | edge | Relative or http image srcs go to `data-src` | false | `ImageView` shows kind `other` as "Image not shown", so these were never loaded. | reject |
