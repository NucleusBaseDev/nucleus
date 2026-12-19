import { skipToken, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { useReducedMotion } from 'motion/react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError, command } from '../../data/client'
import { LOCAL_DATA_LEFT, orgsQuery, signIn } from '../../data/queries'
import { announce } from '../../ui/announce'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { requestHeadingFocus } from '../../ui/focus'
import { KnowIcon, LockIcon, PlanIcon, TrackIcon, UserIcon } from '../../ui/icons'
import { LoginWordmark, Lockup } from '../../ui/Logo'
import { ThemeSwitch } from '../../ui/ThemeSwitch'
import { copy, lockoutSentence, lockoutValue } from './copy'
import { ErrorSlot, Field } from './Field'
import { safeDestination } from './destination'
import './auth.css'

/** Sign-in success timings (EXPERIENCE Motion). */
const SWEEP_MS = 420
const FADE_MS = 300
const FADE_REDUCED_MS = 150
const HOLD_MS = 1000

type Phase = 'idle' | 'busy' | 'sweep' | 'fade' | 'loader'

/**
 * Login (DESIGN Components → Login; mockups/key-login.html): split poster
 * hero beside a calm sign-in card, in one rounded container over a margin of
 * room. On success the button fills, the whole screen fades into the branded
 * loader, and the app opens on the landing screen.
 */
export function LoginPage() {
  const qc = useQueryClient()
  const dataLeft = useQuery<boolean>({ queryKey: LOCAL_DATA_LEFT, queryFn: skipToken }).data
  const navigate = useNavigate()
  const destination = safeDestination(useSearch({ from: '/login' }).redirect)
  const reduceMotion = useReducedMotion() ?? false
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [lockUntil, setLockUntil] = useState<number | null>(null)
  const [lockOver, setLockOver] = useState(false)
  const [now, setNow] = useState(() => Date.now())
  const [phase, setPhase] = useState<Phase>('idle')
  const userRef = useRef<HTMLInputElement>(null)
  const passRef = useRef<HTMLInputElement>(null)
  const submitting = useRef(false)

  const remaining = lockUntil ? Math.max(0, Math.ceil((lockUntil - now) / 1000)) : 0
  const locked = lockUntil !== null && remaining > 0

  // Lockout countdown: once a second; at zero the sentence is replaced.
  useEffect(() => {
    if (lockUntil === null) return
    const t = setInterval(() => {
      const n = Date.now()
      setNow(n)
      if (n >= lockUntil) {
        setLockUntil(null)
        setLockOver(true)
        announce(copy.lockoutOver)
      }
    }, 1000)
    return () => clearInterval(t)
  }, [lockUntil])

  // Once the loader is fully shown: hold at least 1 s and until the landing
  // data is loaded, then open the app with focus on its h1.
  useEffect(() => {
    if (phase !== 'loader') return
    let live = true
    const started = Date.now()
    qc.fetchQuery(orgsQuery)
      .catch(() => [])
      .then(async (orgs) => {
        const wait = HOLD_MS - (Date.now() - started)
        if (wait > 0) await new Promise((r) => setTimeout(r, wait))
        if (!live) return
        requestHeadingFocus()
        if (destination) void navigate({ href: destination })
        else if (orgs.length > 0) void navigate({ to: '/o/$orgId', params: { orgId: orgs[0].id } })
        else void navigate({ to: '/' })
      })
    return () => {
      live = false
    }
  }, [phase, qc, navigate, destination])

  const succeed = () => {
    if (reduceMotion) {
      // No sweep: a quick crossfade to the loader on the press.
      setPhase('fade')
      setTimeout(() => setPhase('loader'), FADE_REDUCED_MS)
      return
    }
    setPhase('sweep')
    setTimeout(() => setPhase('fade'), SWEEP_MS)
    setTimeout(() => setPhase('loader'), SWEEP_MS + FADE_MS)
  }

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (submitting.current || phase !== 'idle' || locked) return
    if (!username.trim()) return userRef.current?.focus()
    if (!password) return passRef.current?.focus()
    submitting.current = true
    setPhase('busy')
    try {
      await signIn(qc, username, password)
      // Seeding is best-effort: an unavailable or unknown browser zone leaves
      // the server's UTC fallback in effect. The server preserves an existing preference.
      try {
        const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone
        if (timeZone) await command('settings.SeedTimeZone', { timeZone })
      } catch { /* Sign-in succeeds even if the preference cannot be seeded. */ }
      setError(null)
      setLockOver(false)
      succeed()
    } catch (err) {
      submitting.current = false
      setPhase('idle')
      setPassword('')
      setLockOver(false)
      if (err instanceof ApiError && err.code === 'rate_limited') {
        const raw = Number(err.details?.retryAfterSeconds)
        const secs = Number.isFinite(raw) && raw > 0 ? Math.ceil(raw) : 900
        setError(null)
        setNow(Date.now())
        setLockUntil(Date.now() + secs * 1000)
        announce(lockoutSentence(secs))
      } else {
        const msg =
          err instanceof ApiError && err.code === 'unauthenticated'
            ? err.details?.reason === 'deactivated'
              ? copy.deactivated
              : copy.invalidCredentials
            : copy.unreachable
        setError(msg)
        announce(msg)
      }
      passRef.current?.focus()
    }
  }

  const transitioning = phase === 'sweep' || phase === 'fade' || phase === 'loader'
  const msgId = 'login-message'
  const hasMessage = !!error || locked || lockOver

  return (
    <div className="login-room" data-testid="login">
      <div className="login" inert={transitioning || undefined}>
        <section className="login-hero" aria-label="Nucleus">
          <div className="login-lockup">
            <Lockup size={32} variant="login" />
          </div>
          <p className="login-eyebrow">Your work has a home</p>
          <h1 className="login-headline">
            <span>PLAN IT</span>
            <span>TRACK IT</span>
            <span className="login-know">KNOW IT</span>
          </h1>
          <p className="login-sub">
            Projects, issues and knowledge stay connected, so you can go from question to decision without losing context.
          </p>
          <div className="login-steps" aria-hidden="true">
            <div className="login-steps-line" />
            <div className="login-step">
              <span className="login-step-tile">
                <PlanIcon size={22} />
              </span>
              <b>Plan</b>
            </div>
            <div className="login-step">
              <span className="login-step-tile">
                <TrackIcon size={22} />
              </span>
              <b>Track</b>
            </div>
            <div className="login-step">
              <span className="login-step-tile">
                <KnowIcon size={22} />
              </span>
              <b>Know</b>
            </div>
          </div>
          <div className="login-giant" aria-hidden="true">
            <LoginWordmark />
          </div>
        </section>
        <section className="login-right">
          <ThemeSwitch className="corner-theme" />
          <main className="login-card">
            <h2 className="login-title">Welcome back</h2>
            <p className="login-subline">Sign in to continue</p>
            {dataLeft && (
              <p className="notice" role="alert" data-testid="local-data-notice">
                {copy.localDataLeft}
              </p>
            )}
            <form onSubmit={onSubmit} noValidate>
              <Field
                id="login-username"
                label="Username"
                icon={<UserIcon />}
                autoComplete="username"
                placeholder="Your username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                inputRef={userRef}
                errorId={msgId}
                invalid={!!error}
                autoFocus
              />
              <Field
                id="login-password"
                label="Password"
                icon={<LockIcon />}
                type="password"
                autoComplete="current-password"
                placeholder="Your password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                inputRef={passRef}
                errorId={msgId}
                invalid={!!error}
                reveal
              />
              <ErrorSlot id={msgId}>
                {error ??
                  (locked ? (
                    <>
                      {copy.lockoutLead}
                      <span aria-live="off" data-testid="lockout-countdown">
                        {lockoutValue(remaining)}
                      </span>
                      .
                    </>
                  ) : lockOver ? (
                    <span className="auth-ok">{copy.lockoutOver}</span>
                  ) : null)}
              </ErrorSlot>
              <button
                type="submit"
                className="btn-primary login-submit"
                data-phase={phase}
                aria-disabled={locked || phase !== 'idle' || undefined}
                aria-busy={phase === 'busy' || undefined}
                aria-describedby={locked && hasMessage ? msgId : undefined}
              >
                <span className="login-submit-fill" aria-hidden="true" />
                <span className="login-submit-label">{phase === 'busy' ? 'Signing in…' : 'Sign in to Nucleus'}</span>
              </button>
            </form>
          </main>
        </section>
      </div>
      {(phase === 'fade' || phase === 'loader') && (
        <div className={reduceMotion ? 'signin-overlay signin-overlay-reduced' : 'signin-overlay'} data-testid="signin-overlay">
          <BrandedLoader inline />
        </div>
      )}
    </div>
  )
}
