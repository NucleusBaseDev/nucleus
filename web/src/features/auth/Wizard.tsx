import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from 'react'
import { ApiError, newId } from '../../data/client'
import { useUpdateAppearance } from '../../data/preferences'
import { createOrg, setOrgMode, setupRoot, useSession } from '../../data/queries'
import { announce } from '../../ui/announce'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { requestHeadingFocus } from '../../ui/focus'
import { ArrowLeftIcon, ArrowRightIcon, CheckIcon, KeyIcon, LockIcon, PersonIcon, TeamIcon, UserIcon } from '../../ui/icons'
import { Lockup } from '../../ui/Logo'
import type { ThemeChoice } from '../../ui/theme'
import { AccountSwitch, AppearanceBinding, ThemeOptions } from '../../ui/ThemeSwitch'
import { copy } from './copy'
import { ErrorSlot, Field } from './Field'
import { useScreenTitle } from '../../ui/screenTitle'
import button from '../../ui/button.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './Wizard.module.css'
import cornerTheme from './cornerTheme.module.css'

/** The wizard step hold (EXPERIENCE Motion): exactly 1 s. */
const STEP_HOLD_MS = 1000

type Step = 1 | 2 | 3
const STEP_NAMES = ['Root account', 'Organization', "How you'll work"]

/**
 * First-run wizard (DESIGN First-run wizard; mockups/key-first-run.html):
 * root setup with the one-time token → first organization (with "Skip for
 * now") → "Just me" or "A team". With firstRun false it starts at the
 * organization step: the no-organization state's "Create organization".
 */
export function Wizard({ firstRun }: { firstRun: boolean }) {
  const navigate = useNavigate()
  const [step, setStep] = useState<Step>(firstRun ? 1 : 2)
  useScreenTitle(firstRun ? 'Set up' : 'New organization')
  const [preview, setPreview] = useState<ThemeChoice>()
  const userId = useSession().data?.user?.id
  const { mutate } = useUpdateAppearance(userId)
  // Root setup signs the user in. Carry only an explicit wizard selection.
  const transferred = useRef(false)
  useEffect(() => {
    if (userId && preview && !transferred.current) {
      transferred.current = true
      mutate({ appearance: preview })
    }
  }, [userId, preview, mutate])
  const [loading, setLoading] = useState(false)
  const [org, setOrg] = useState<{ id: string; name: string } | null>(null)
  // One org id for every try, so a retried or repeated create is idempotent
  // (AD-13): Back from step 3 and Continue again returns the same org.
  const [orgId] = useState(newId)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const moved = useRef(false)

  // Step change: the stepper advances, the box shows the branded loader for
  // exactly 1 s, then the next step with focus on its heading.
  const go = (next: Step) => {
    moved.current = true
    setStep(next)
    setLoading(true)
    setTimeout(() => setLoading(false), STEP_HOLD_MS)
  }
  useEffect(() => {
    if (!loading && moved.current) headingRef.current?.focus()
  }, [loading, step])

  const finish = (orgId?: string) => {
    requestHeadingFocus()
    if (orgId) void navigate({ to: '/o/$orgId', params: { orgId } })
    else void navigate({ to: '/' })
  }

  return (
    <div className={styles.wizardRoom} data-testid="wizard">
      <AppearanceBinding preview={userId ? undefined : preview} />
      {userId ? <AccountSwitch className={cornerTheme.cornerTheme} /> : (
        <ThemeOptions className={cornerTheme.cornerTheme} choice={preview ?? 'system'} pick={setPreview} />
      )}
      <main className={styles.wizardBox}>
        <header className={styles.wizardTop}>
          <Lockup size={22} />
          <ol className={styles.wizardSteps} aria-label="Setup steps">
            {STEP_NAMES.map((name, i) => {
              const n = i + 1
              const state = n < step ? 'done' : n === step ? 'current' : 'todo'
              return (
                <li key={name} className={styles.wizardStep} data-state={state} aria-current={state === 'current' ? 'step' : undefined}>
                  {i > 0 && <span className={styles.stepLine} data-done={n <= step || undefined} aria-hidden="true" />}
                  <i aria-hidden="true">{state === 'done' ? <CheckIcon size={12} /> : n}</i>
                  {name}
                  {state === 'done' && <span className={srOnly.srOnly}> (done)</span>}
                </li>
              )
            })}
          </ol>
        </header>
        {loading ? (
          <div className={styles.stepLoading}>
            <BrandedLoader inline />
          </div>
        ) : step === 1 ? (
          <RootStep headingRef={headingRef} onDone={() => go(2)} />
        ) : step === 2 ? (
          <OrgStep
            headingRef={headingRef}
            firstRun={firstRun}
            orgId={orgId}
            created={org}
            onDone={(o) => {
              setOrg(o)
              go(3)
            }}
            onSkip={() => finish()}
            onBack={firstRun ? undefined : () => finish()}
          />
        ) : (
          <ModeStep headingRef={headingRef} org={org!} onBack={() => go(2)} onDone={() => finish(org!.id)} />
        )}
      </main>
    </div>
  )
}

type HeadingRef = React.RefObject<HTMLHeadingElement | null>

// "Enter continues" on every step, also from the focused heading or a choice
// card (inputs submit on Enter by themselves; buttons keep their own Enter).
function enterContinues(e: KeyboardEvent<HTMLFormElement>) {
  const t = e.target as HTMLElement
  if (e.key !== 'Enter' || e.defaultPrevented || t instanceof HTMLButtonElement || t instanceof HTMLInputElement || t instanceof HTMLTextAreaElement) return
  e.preventDefault()
  e.currentTarget.requestSubmit()
}

function StepHead({ headingRef, eyebrow, title, children }: { headingRef: HeadingRef; eyebrow: string; title: string; children: ReactNode }) {
  return (
    <>
      <p className={styles.stepEyebrow}>{eyebrow}</p>
      <h1 className={styles.stepTitle} ref={headingRef} tabIndex={-1}>
        {title}
      </h1>
      <p className={styles.stepLead}>{children}</p>
    </>
  )
}

// ---- step 1 · root setup ----------------------------------------------------

function RootStep({ headingRef, onDone }: { headingRef: HeadingRef; onDone: () => void }) {
  const qc = useQueryClient()
  const [token, setToken] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<{ field: 'token' | 'password' | 'confirm'; msg: string } | null>(null)
  const tokenRef = useRef<HTMLInputElement>(null)
  const passwordRef = useRef<HTMLInputElement>(null)
  const confirmRef = useRef<HTMLInputElement>(null)

  const fail = (field: 'token' | 'password' | 'confirm', msg: string, focus: 'token' | 'password' | 'confirm' = field) => {
    setErr({ field, msg })
    setPassword('')
    setConfirm('')
    announce(msg)
    // After React clears the passwords.
    setTimeout(() => ({ token: tokenRef, password: passwordRef, confirm: confirmRef })[focus].current?.focus())
  }

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    if (!token.trim()) return fail('token', copy.tokenInvalid)
    if ([...password].length < 12) return fail('password', copy.passwordShort)
    if ([...password].length > 1024) return fail('password', copy.passwordLong)
    if (password !== confirm) return fail('confirm', copy.mismatch, 'password')
    setBusy(true)
    try {
      await setupRoot(qc, token.trim(), password)
      onDone()
    } catch (e) {
      setBusy(false)
      const reason = e instanceof ApiError ? e.details?.reason : undefined
      if (reason === 'token_used') fail('token', copy.tokenUsed)
      else if (reason === 'password_short') fail('password', copy.passwordShort)
      else if (reason === 'password_long') fail('password', copy.passwordLong)
      else if (e instanceof ApiError && e.code === 'validation') fail('token', copy.tokenInvalid)
      else fail('token', copy.unreachable)
    }
  }

  return (
    <form className={styles.stepForm} onSubmit={onSubmit} onKeyDown={enterContinues} noValidate>
      <StepHead headingRef={headingRef} eyebrow="Step 1 of 3" title="Set up the root account">
        Paste the one-time setup token printed in the server log.
      </StepHead>
      <Field
        id="setup-token"
        label="Setup token"
        icon={<KeyIcon />}
        mono
        autoComplete="off"
        value={token}
        onChange={(e) => setToken(e.target.value)}
        inputRef={tokenRef}
        help="Works once. It stops working after this step."
        errorId="setup-token-error"
        invalid={err?.field === 'token'}
        autoFocus
      />
      {err?.field === 'token' && <ErrorSlot id="setup-token-error">{err.msg}</ErrorSlot>}
      <Field id="setup-username" label="Username" icon={<UserIcon />} autoComplete="username" value="root" readOnly />
      <Field
        id="setup-password"
        label="Password"
        icon={<LockIcon />}
        type="password"
        autoComplete="new-password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        inputRef={passwordRef}
        help="At least 12 characters."
        errorId={err?.field === 'confirm' ? 'setup-confirm-error' : 'setup-password-error'}
        invalid={err?.field === 'password' || err?.field === 'confirm'}
        reveal
      />
      {err?.field === 'password' && <ErrorSlot id="setup-password-error">{err.msg}</ErrorSlot>}
      <Field
        id="setup-confirm"
        label="Confirm password"
        icon={<LockIcon />}
        type="password"
        autoComplete="new-password"
        value={confirm}
        onChange={(e) => setConfirm(e.target.value)}
        inputRef={confirmRef}
        errorId="setup-confirm-error"
        invalid={err?.field === 'confirm'}
        reveal
      />
      {err?.field === 'confirm' && <ErrorSlot id="setup-confirm-error">{err.msg}</ErrorSlot>}
      <footer className={styles.stepFoot}>
        <span className={styles.enterHint}>Enter to continue</span>
        <button type="submit" className={`${button.primaryButton} ${styles.nextButton}`} aria-disabled={busy || undefined}>
          Create root account
          <ArrowRightIcon />
        </button>
      </footer>
    </form>
  )
}

// ---- step 2 · organization --------------------------------------------------

function OrgStep({
  headingRef,
  firstRun,
  orgId,
  created,
  onDone,
  onSkip,
  onBack,
}: {
  headingRef: HeadingRef
  firstRun: boolean
  orgId: string
  /** The org this wizard already created (Back from step 3): shown read-only. */
  created: { id: string; name: string } | null
  onDone: (o: { id: string; name: string }) => void
  onSkip: () => void
  onBack?: () => void
}) {
  const qc = useQueryClient()
  const [name, setName] = useState(created?.name ?? '')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const ref = useRef<HTMLInputElement>(null)
  const valid = name.trim().length > 0

  const fail = (msg: string) => {
    setErr(msg)
    announce(msg)
    ref.current?.focus()
  }

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    // Already created: Continue goes on; the name is not changed silently.
    if (created) return onDone(created)
    if (!valid) return fail(copy.orgEmpty)
    if ([...name.trim()].length > 80) return fail(copy.orgLong)
    setBusy(true)
    try {
      const res = await createOrg(qc, name, orgId)
      onDone({ id: res.orgId, name: res.name })
    } catch (e) {
      setBusy(false)
      const reason = e instanceof ApiError ? e.details?.reason : undefined
      fail(reason === 'name_taken' ? copy.orgTaken : reason === 'name_empty' ? copy.orgEmpty : reason === 'name_long' ? copy.orgLong : copy.unreachable)
    }
  }

  const initial = name.trim().charAt(0).toUpperCase()
  return (
    <form className={styles.stepForm} onSubmit={onSubmit} onKeyDown={enterContinues} noValidate>
      <StepHead headingRef={headingRef} eyebrow="Step 2 of 3" title={firstRun ? 'Name your first organization' : 'Name your organization'}>
        {firstRun
          ? 'An organization holds your workspaces. You can rename it later, or skip and create one when you need it.'
          : 'An organization holds your workspaces. You can rename it later.'}
      </StepHead>
      <Field
        id="org-name"
        label="Organization name"
        icon={
          <span className={styles.orgTile} data-field-part="" aria-hidden="true">
            {initial || '·'}
          </span>
        }
        autoComplete="organization"
        maxLength={200}
        value={name}
        onChange={(e) => {
          setName(e.target.value)
          if (err) setErr(null)
        }}
        inputRef={ref}
        errorId="org-name-error"
        invalid={!!err}
        readOnly={!!created}
        help={created ? 'Created. You can rename it later in Settings.' : undefined}
        autoFocus
      />
      <ErrorSlot id="org-name-error">{err}</ErrorSlot>
      <footer className={styles.stepFoot}>
        {onBack && (
          <button type="button" className={button.ghostButton} onClick={onBack}>
            <ArrowLeftIcon />
            Back
          </button>
        )}
        <span className={styles.enterHint}>Enter to continue</span>
        {firstRun && (
          <button type="button" className={button.textButton} onClick={onSkip}>
            Skip for now
          </button>
        )}
        <button
          type="submit"
          className={`${button.primaryButton} ${styles.nextButton}`}
          aria-disabled={!valid || busy || undefined}
          aria-describedby={!valid ? 'org-name-required' : undefined}
        >
          Continue
          <ArrowRightIcon />
        </button>
        <span id="org-name-required" className={srOnly.srOnly}>
          {copy.orgEmpty}
        </span>
      </footer>
    </form>
  )
}

// ---- step 3 · Just me / A team ----------------------------------------------

function ModeStep({
  headingRef,
  org,
  onBack,
  onDone,
}: {
  headingRef: HeadingRef
  org: { id: string; name: string }
  onBack: () => void
  onDone: () => void
}) {
  const qc = useQueryClient()
  const [mode, setMode] = useState<'solo' | 'team'>('solo')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    try {
      await setOrgMode(qc, org.id, mode)
      onDone()
    } catch {
      setBusy(false)
      setErr(copy.unreachable)
      announce(copy.unreachable)
    }
  }

  const choices = [
    { value: 'solo' as const, title: 'Just me', text: 'Members and sharing stay out of the way. Everything else works the same.', Icon: PersonIcon },
    {
      value: 'team' as const,
      title: 'A team',
      text: `Add people to ${org.name} and give them access to an organization, workspace or project.`,
      Icon: TeamIcon,
    },
  ]
  return (
    <form className={styles.stepForm} onSubmit={onSubmit} onKeyDown={enterContinues} noValidate>
      <StepHead headingRef={headingRef} eyebrow={`Step 3 of 3 · ${org.name}`} title="Just you, or a team?">
        This only changes what Nucleus shows. You can switch at any time in Settings.
      </StepHead>
      <div className={styles.modeChoices} role="radiogroup" aria-label="How you'll work">
        {choices.map(({ value, title, text, Icon }) => (
          <label key={value} className={styles.modeChoice} data-testid="wizard-choice" data-focus-ring="within" data-checked={mode === value || undefined}>
            <input type="radio" name="mode" value={value} checked={mode === value} onChange={() => setMode(value)} className={srOnly.srOnly} data-focus-ring="none" />
            <span className={styles.choiceIcon} aria-hidden="true">
              <Icon size={20} />
            </span>
            <span className={styles.choiceRadio} aria-hidden="true">
              {mode === value && <CheckIcon size={12} />}
            </span>
            <b>{title}</b>
            <span className={styles.choiceText}>{text}</span>
          </label>
        ))}
      </div>
      <ErrorSlot id="mode-error">{err}</ErrorSlot>
      <footer className={styles.stepFoot}>
        <button type="button" className={button.ghostButton} onClick={onBack}>
          <ArrowLeftIcon />
          Back
        </button>
        <span className={styles.enterHint}>Enter to continue</span>
        <button type="submit" className={`${button.primaryButton} ${styles.nextButton}`} aria-disabled={busy || undefined}>
          Open Nucleus
          <ArrowRightIcon />
        </button>
      </footer>
    </form>
  )
}
