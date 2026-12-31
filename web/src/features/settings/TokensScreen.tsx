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
import { useScreenTitle } from '../../ui/screenTitle'
import settingsScreen from './settingsScreen.module.css'
import accountList from './accountList.module.css'
import button from '../../ui/button.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import styles from './TokensScreen.module.css'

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
  useScreenTitle('Access tokens')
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
    <section className={settingsScreen.settingsScreen} aria-labelledby="tokens-title" data-testid="tokens-screen">
      <h1 className={settingsScreen.screenTitle} id="tokens-title" ref={heading} tabIndex={-1}>
        Access tokens
      </h1>
      <p className={settingsScreen.screenLead}>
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
    <form className={styles.createForm} onSubmit={(e) => void submit(e)} noValidate>
      <label className={field.fieldLabel} htmlFor={id}>
        Token name
      </label>
      <div className={styles.createRow}>
        <input
          id={id}
          ref={inputRef}
          className={`${field.fieldInput} ${styles.tokenNameInput}`}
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
        <button type="submit" className={button.primaryButton} aria-disabled={busy || undefined} data-testid="create-token">
          {busy ? 'Creating…' : 'Create token'}
        </button>
      </div>
      {error && (
        <p className={field.fieldError} id={`${id}-error`} data-testid="token-error">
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
    <section className={styles.newToken} aria-labelledby="token-new-title" data-testid="new-token-panel">
      <h2 className={styles.newTokenTitle} id="token-new-title">
        Token “{secret.name}” created
      </h2>
      <p className={styles.onceWarning}>You won't see this token again.</p>
      <CopyBlock text={secret.token} what="token" testid="new-token" buttonRef={copyToken} />
      <h3 className={styles.clientTitle}>Claude Code</h3>
      <CopyBlock text={claudeCodeCommand(origin, secret.token)} what="Claude Code command" testid="claude-command" />
      <h3 className={styles.clientTitle}>Other MCP clients</h3>
      <CopyBlock text={mcpJsonConfig(origin, secret.token)} what="MCP configuration" testid="mcp-config" />
      <div className={styles.newTokenActions}>
        <button type="button" className={button.ghostButton} onClick={onDone} data-testid="token-done">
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
    <div className={styles.copyBlock}>
      <pre className={styles.copyText} ref={block} data-testid={testid}>
        {text}
      </pre>
      <button type="button" className={`${button.ghostButton} ${button.smallButton} ${styles.copyButton}`} ref={buttonRef} onClick={() => void copy()} aria-label={`Copy ${what}`}>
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
    <section className={settingsScreen.settingsSection} aria-labelledby="token-list-title">
      <h2 className={settingsScreen.sectionTitle} id="token-list-title" ref={heading} tabIndex={-1}>
        Your tokens
      </h2>
      {q.isPending && <p className={hint.quietNote}>Loading…</p>}
      {q.isError && !q.data && (
        <p className={hint.quietNote} role="alert">
          Your tokens couldn’t be loaded.{' '}
          <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => void q.refetch()}>
            Retry
          </button>
        </p>
      )}
      {q.data && tokens.length === 0 && (
        <p className={hint.quietNote} data-testid="tokens-empty">
          No access tokens yet.
        </p>
      )}
      {tokens.length > 0 && (
        <ul className={accountList.accountList}>
          {tokens.map((t) => (
            <li key={t.id} className={accountList.accountRow} data-revoked={t.revokedAt ? '' : undefined} data-testid="token-row">
              <div className={accountList.accountText}>
                <p className={accountList.accountHead}>
                  <span className={accountList.accountName}>{t.name}</span>
                  <code className={`${hint.monoHint} ${accountList.accountHint}`}>nuc_{t.prefixHint}…</code>
                </p>
                <p className={accountList.accountMeta}>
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
                  className={button.dangerButton}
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
        <button type="button" className={`${button.ghostButton} ${button.smallButton} ${styles.moreTokens}`} disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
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
        <AlertDialog.Overlay className={dialog.scrim} />
        <AlertDialog.Content
          className={dialog.dialogBox}
          data-testid="revoke-dialog"
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            close.current()
          }}
        >
          <AlertDialog.Title className={dialog.dialogTitle}>Revoke “{p.token.name}”?</AlertDialog.Title>
          <AlertDialog.Description className={dialog.dialogText}>
            Anything using this token loses access at once. This can’t be undone.
          </AlertDialog.Description>
          {error && <p className={field.fieldError}>{error}</p>}
          <div className={dialog.dialogActions}>
            <AlertDialog.Cancel className={button.ghostButton}>Cancel</AlertDialog.Cancel>
            <button type="button" className={button.dangerButton} aria-disabled={busy || undefined} onClick={() => void confirm()} data-testid="confirm-revoke">
              {busy ? 'Revoking…' : 'Revoke token'}
            </button>
          </div>
        </AlertDialog.Content>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
