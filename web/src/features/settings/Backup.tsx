import { useEffect, useState, type FormEvent } from 'react'
import { getBackup, saveBackupS3, startBackup, type BackupDestination, type BackupState } from '../../data/client'

export function Backup() {
  const [state, setState] = useState<BackupState>()
  const [loadFailed, setLoadFailed] = useState(false)
  const [destination, setDestination] = useState<BackupDestination>('local')
  const [pending, setPending] = useState<'start' | 'save'>()
  const [startFailed, setStartFailed] = useState(false)
  const [saveError, setSaveError] = useState('')
  const [saved, setSaved] = useState(false)
  const run = state?.run
  const running = run?.status === 'running'

  // Read on entry, then schedule only one poll at a time until the run finishes.
  useEffect(() => {
    if (loadFailed || (state && !running)) return
    const controller = new AbortController()
    const read = () => {
      void getBackup(controller.signal).then(
        (result) => { if (!controller.signal.aborted) setState(result) },
        () => { if (!controller.signal.aborted) setLoadFailed(true) },
      )
    }
    const timer = state ? window.setTimeout(read, 1000) : undefined
    if (!state) read()
    return () => {
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [state, running, loadFailed])

  const start = async () => {
    setPending('start')
    setStartFailed(false)
    try {
      const result = await startBackup(destination)
      setState(result)
      // S3 is an explicit choice for one run only.
      setDestination('local')
    } catch {
      setStartFailed(true)
    } finally {
      setPending(undefined)
    }
  }

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = event.currentTarget
    const data = new FormData(form)
    const field = (name: string) => String(data.get(name) ?? '').trim()
    const accessKey = field('accessKey')
    const secretKey = field('secretKey')
    if ((!accessKey || !secretKey) && (accessKey || secretKey || !state?.s3?.hasCredentials)) {
      setSaveError('Enter both the access key and the secret key.')
      return
    }
    setPending('save')
    setSaveError('')
    setSaved(false)
    try {
      const result = await saveBackupS3({
        endpoint: field('endpoint'),
        region: field('region'),
        bucket: field('bucket'),
        prefix: field('prefix') || undefined,
        ...(accessKey && { accessKey, secretKey }),
      })
      form.reset()
      setState(result)
      setSaved(true)
    } catch {
      setSaveError('Couldn’t save the S3 destination. Check the fields and try again.')
    } finally {
      setPending(undefined)
    }
  }

  const busy = !!pending || running
  const s3 = state?.s3
  return (
    <>
      {loadFailed && (
        <div role="alert">
          <p className="field-error">Couldn’t check backup status.</p>
          <button type="button" className="btn-ghost" onClick={() => setLoadFailed(false)}>Retry</button>
        </div>
      )}
      {!state && !loadFailed && <p role="status" className="token-note">Loading backup settings…</p>}
      {state && (
        <>
          <section className="token-section">
            <h2 className="token-list-title">Backup</h2>
            <label className="field-label">
              Destination
              <select className="field-input field-select" disabled={busy} value={destination}
                onChange={(event) => setDestination(event.target.value === 's3' ? 's3' : 'local')}>
                <option value="local">Local</option>
                <option value="s3" disabled={!s3?.hasCredentials}>S3</option>
              </select>
            </label>
            <div className="setting-actions">
              <button type="button" className="btn-primary" disabled={busy} onClick={() => void start()}>Start backup</button>
            </div>
            {startFailed ? (
              <p role="alert" className="field-error">Couldn’t start the backup. Try again.</p>
            ) : pending === 'start' ? (
              <p role="status" className="token-note">Starting backup…</p>
            ) : run && (
              <p role={run.status === 'failed' ? 'alert' : 'status'} className={run.status === 'failed' ? 'field-error' : 'token-note'}>
                {run.destination === 's3' ? 'S3' : 'Local'} backup {run.status}
                {run.setName && <> · {run.setName}</>}
                {run.error && <> · {run.error}</>}
              </p>
            )}
          </section>
          <form className="token-section" aria-labelledby="s3-title" onSubmit={save} onChange={() => { setSaved(false); setSaveError('') }}>
            <h2 id="s3-title" className="token-list-title">S3-compatible storage</h2>
            <p className="setting-help">{s3?.hasCredentials
              ? 'Credentials saved. Leave both keys blank to keep them.'
              : 'Save credentials to enable S3 backups.'}</p>
            {state.s3Error && <p className="field-error" role="alert">{state.s3Error}</p>}
            <fieldset className="backup-fields" disabled={busy} key={JSON.stringify(s3)}>
              <label className="field-label">HTTPS endpoint
                <input className="field-input" name="endpoint" type="url" pattern="https://.+" required defaultValue={s3?.endpoint} />
              </label>
              <label className="field-label">Region
                <input className="field-input" name="region" required defaultValue={s3?.region} />
              </label>
              <label className="field-label">Bucket
                <input className="field-input" name="bucket" required defaultValue={s3?.bucket} />
              </label>
              <label className="field-label">Prefix (optional)
                <input className="field-input" name="prefix" defaultValue={s3?.prefix} />
              </label>
              <label className="field-label">Access key
                <input className="field-input" name="accessKey" type="password" autoComplete="new-password" />
              </label>
              <label className="field-label">Secret key
                <input className="field-input" name="secretKey" type="password" autoComplete="new-password" />
              </label>
            </fieldset>
            <button className="btn-ghost" type="submit" disabled={busy}>{pending === 'save' ? 'Saving…' : 'Save S3 destination'}</button>
            {saved && <p className="token-note" role="status">S3 destination saved.</p>}
            {saveError && <p className="field-error" role="alert">{saveError}</p>}
          </form>
        </>
      )}
    </>
  )
}
