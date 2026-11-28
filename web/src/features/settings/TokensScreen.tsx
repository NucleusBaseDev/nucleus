import { useQueryClient } from '@tanstack/react-query'
import { AlertDialog } from 'radix-ui'
import { useEffect, useId, useRef, useState, type FormEvent, type RefObject } from 'react'
import { flushSync } from 'react-dom'
import { newId, type TokenJSON } from '../../data/client'
import { relativeTime } from '../../data/history'
import {
  claudeCodeCommand,
  createToken,
  mayHaveCreated,
  mcpJsonConfig,
  revokeToken,
  tokenErrorCopy,
  tokenNameProblem,
  useTokens,
} from '../../data/tokens'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import './settings.css'

type Secret = { name: string; token: string }

/**
 * Access tokens (EXPERIENCE Access tokens, FR-56): create a named token,
 * shown once with Copy and how to connect a client, and revoke tokens. The
 * secret lives only in this component's state: leaving the screen or
 * reloading forgets it.
 */
export function TokensScreen() {
  const heading = useRef<HTMLHeadingElement>(null)
  const nameInput = useRef<HTMLInputElement>(null)
  useHeadingFocus(heading)
  const [secret, setSecret] = useState<Secret | null>(null)
  const back = useRef(false)

  // A page kept for Back/Forward must not keep the secret on screen.
  useEffect(() => {
    const forget = () => flushSync(() => setSecret(null))
    window.addEventListener('pagehide', forget)
    return () => window.removeEventListener('pagehide', forget)
  }, [])
  // After Done, the name field takes focus again.
  useEffect(() => {
    if (!secret && back.current) {
      back.current = false
      nameInput.current?.focus()
    }
  }, [secret])

  return (
    <section className="settings" aria-labelledby="tokens-title" data-testid="tokens-screen">
      <h1 className="settings-title" id="tokens-title" ref={heading} tabIndex={-1}>
        Access tokens
      </h1>
      <p className="settings-lead">
        Agents such as Claude Code, Cursor and Codex use an access token to reach Nucleus over MCP. A token acts as you.
      </p>
      {secret ? (
        <NewToken
          secret={secret}
          onDone={() => {
            back.current = true
            setSecret(null)
          }}
        />
      ) : (
        <CreateToken inputRef={nameInput} onCreated={setSecret} />
      )}
      <TokenList />
    </section>
  )
}

function CreateToken({ inputRef, onCreated }: { inputRef: RefObject<HTMLInputElement | null>; onCreated: (s: Secret) => void }) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const id = useId()
  // The tokenId of a create whose outcome is unknown: trying again with the
  // same name reuses it, so one token is never made twice.
  const tokenId = useRef<string | null>(null)

  const fail = (text: string) => {
    setError(text)
    announce(text, 'assertive')
    inputRef.current?.focus()
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    const problem = tokenNameProblem(name)
    if (problem) return fail(problem)
    setBusy(true)
    setError(null)
    const using = (tokenId.current ??= newId())
    try {
      const t = await createToken(qc, using, name.trim())
      tokenId.current = null
      setName('')
      if (t.token) onCreated({ name: t.name, token: t.token })
      else fail(`“${t.name}” was created, but its token can’t be shown again. Revoke it and create another.`)
    } catch (err) {
      if (!mayHaveCreated(err)) tokenId.current = null
      fail(tokenErrorCopy(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="token-create" onSubmit={(e) => void submit(e)} noValidate>
      <label className="field-label" htmlFor={id}>
        Token name
      </label>
      <div className="token-create-row">
        <input
          id={id}
          ref={inputRef}
          className="field-input"
          value={name}
          placeholder="Claude Code"
          maxLength={160}
          autoComplete="off"
          readOnly={busy}
          aria-invalid={!!error || undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          onChange={(e) => {
            setName(e.target.value)
            setError(null)
            tokenId.current = null
          }}
          data-testid="token-name"
        />
        <button type="submit" className="btn-primary" aria-disabled={busy || undefined} data-testid="create-token">
          {busy ? 'Creating…' : 'Create token'}
        </button>
      </div>
      {error && (
        <p className="field-error" id={`${id}-error`} data-testid="token-error">
          {error}
        </p>
      )}
    </form>
  )
}

/** The one time the secret is shown: the token, and how to connect a client with it. */
function NewToken({ secret, onDone }: { secret: Secret; onDone: () => void }) {
  const origin = window.location.origin
  const copyToken = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    copyToken.current?.focus()
    announce('Token created. You won’t see this token again.')
  }, [])
  return (
    <section className="token-new" aria-labelledby="token-new-title" data-testid="new-token-panel">
      <h2 className="token-new-title" id="token-new-title">
        Token “{secret.name}” created
      </h2>
      <p className="token-warning">You won't see this token again.</p>
      <CopyBlock text={secret.token} what="token" testid="new-token" buttonRef={copyToken} />
      <h3 className="token-sub">Claude Code</h3>
      <CopyBlock text={claudeCodeCommand(origin, secret.token)} what="Claude Code command" testid="claude-command" />
      <h3 className="token-sub">Other MCP clients</h3>
      <CopyBlock text={mcpJsonConfig(origin, secret.token)} what="MCP configuration" testid="mcp-config" />
      <div className="token-new-actions">
        <button type="button" className="btn-ghost" onClick={onDone} data-testid="token-done">
          Done
        </button>
      </div>
    </section>
  )
}

function CopyBlock({ text, what, testid, buttonRef }: { text: string; what: string; testid: string; buttonRef?: RefObject<HTMLButtonElement | null> }) {
  const [copied, setCopied] = useState(false)
  const block = useRef<HTMLPreElement>(null)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
      announce(`Copied the ${what}`)
    } catch {
      // No clipboard access (plain HTTP on another host, or refused): select it to copy by hand.
      if (block.current) window.getSelection()?.selectAllChildren(block.current)
      announce(`Couldn’t copy. The ${what} is selected: copy it from there.`, 'assertive')
    }
  }
  return (
    <div className="copy-block">
      <pre className="copy-text" ref={block} data-testid={testid}>
        {text}
      </pre>
      <button type="button" className="btn-ghost btn-small" ref={buttonRef} onClick={() => void copy()} aria-label={`Copy ${what}`}>
        {copied ? 'Copied' : 'Copy'}
      </button>
    </div>
  )
}

const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })

function TokenList() {
  const q = useTokens()
  const tokens = q.data?.pages.flatMap((p) => p.tokens) ?? []
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 30_000)
    return () => clearInterval(t)
  }, [])
  const [asking, setAsking] = useState<TokenJSON | null>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const buttons = useRef(new Map<string, HTMLButtonElement>())
  // Where focus goes when the confirmation closes: a token's Revoke button, else the list heading.
  const focusNext = useRef<string | undefined>(undefined)

  const ask = (t: TokenJSON) => {
    focusNext.current = t.id
    setAsking(t)
  }
  // `before` is the list as it was when the user confirmed, t still active in it.
  const revoked = (t: TokenJSON, before: TokenJSON[]) => {
    // The next active row, else the previous one (EXPERIENCE Focus management).
    const active = before.filter((x) => !x.revokedAt || x.id === t.id)
    const i = active.findIndex((x) => x.id === t.id)
    focusNext.current = (active[i + 1] ?? active[i - 1])?.id
    announce(`Revoked ${t.name}`)
    // An answer that arrives after Cancel must not close another token's question.
    setAsking((open) => (open?.id === t.id ? null : open))
  }

  return (
    <section className="token-section" aria-labelledby="token-list-title">
      <h2 className="token-list-title" id="token-list-title" ref={heading} tabIndex={-1}>
        Your tokens
      </h2>
      {q.isPending && <p className="token-note">Loading…</p>}
      {q.isError && !q.data && (
        <p className="token-note" role="alert">
          Your tokens couldn’t be loaded.{' '}
          <button type="button" className="btn-ghost btn-small" onClick={() => void q.refetch()}>
            Retry
          </button>
        </p>
      )}
      {q.data && tokens.length === 0 && (
        <p className="token-note" data-testid="tokens-empty">
          No access tokens yet.
        </p>
      )}
      {tokens.length > 0 && (
        <ul className="token-list">
          {tokens.map((t) => (
            <li key={t.id} className="token-row" data-revoked={t.revokedAt ? '' : undefined} data-testid="token-row">
              <div className="token-text">
                <p className="token-head">
                  <span className="token-name">{t.name}</span>
                  <code className="token-hint">nuc_{t.prefixHint}…</code>
                </p>
                <p className="token-meta">
                  <span>
                    Created <time dateTime={t.createdAt}>{day(t.createdAt)}</time>
                  </span>
                  <span data-testid="token-used">
                    {t.lastUsedAt ? (
                      <>
                        Last used <time dateTime={t.lastUsedAt}>{relativeTime(t.lastUsedAt, now)}</time>
                      </>
                    ) : (
                      'Never used'
                    )}
                  </span>
                  {t.revokedAt && (
                    <span>
                      Revoked <time dateTime={t.revokedAt}>{day(t.revokedAt)}</time>
                    </span>
                  )}
                </p>
              </div>
              {!t.revokedAt && (
                <button
                  type="button"
                  className="btn-danger"
                  aria-label={`Revoke ${t.name}`}
                  ref={(el) => {
                    if (el) buttons.current.set(t.id, el)
                    else buttons.current.delete(t.id)
                  }}
                  onClick={() => ask(t)}
                >
                  Revoke
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {q.hasNextPage && (
        <button type="button" className="btn-ghost btn-small token-more" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
          Show older
        </button>
      )}
      {asking && (
        <ConfirmRevoke
          key={asking.id}
          token={asking}
          onCancel={() => setAsking(null)}
          onRevoked={() => revoked(asking, tokens)}
          onCloseFocus={() => ((focusNext.current && buttons.current.get(focusNext.current)) || heading.current)?.focus()}
        />
      )}
    </section>
  )
}

/** Revoking asks first; focus starts on Cancel. */
function ConfirmRevoke(p: { token: TokenJSON; onCancel: () => void; onRevoked: () => void; onCloseFocus: () => void }) {
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // Runs when the dialog leaves the screen, after Radix has let go of focus.
  const close = useRef(p.onCloseFocus)
  useEffect(() => {
    close.current = p.onCloseFocus
  })

  const confirm = async () => {
    if (busy) return
    setBusy(true)
    setError(null)
    try {
      await revokeToken(qc, p.token.id)
      p.onRevoked()
    } catch (err) {
      const text = tokenErrorCopy(err)
      setError(text)
      announce(text, 'assertive')
      setBusy(false)
    }
  }

  return (
    <AlertDialog.Root open onOpenChange={(o) => !o && p.onCancel()}>
      <AlertDialog.Portal>
        <AlertDialog.Overlay className="sheet-scrim" />
        <AlertDialog.Content
          className="dialog"
          data-testid="revoke-dialog"
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            close.current()
          }}
        >
          <AlertDialog.Title className="dialog-title">Revoke “{p.token.name}”?</AlertDialog.Title>
          <AlertDialog.Description className="dialog-text">
            Anything using this token loses access at once. This can’t be undone.
          </AlertDialog.Description>
          {error && <p className="field-error">{error}</p>}
          <div className="dialog-actions">
            <AlertDialog.Cancel className="btn-ghost">Cancel</AlertDialog.Cancel>
            <button type="button" className="btn-danger" aria-disabled={busy || undefined} onClick={() => void confirm()} data-testid="confirm-revoke">
              {busy ? 'Revoking…' : 'Revoke token'}
            </button>
          </div>
        </AlertDialog.Content>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
