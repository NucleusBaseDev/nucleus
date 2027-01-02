import { useEffect, useId, useState, type FormEvent } from 'react'
import { Button } from '../../ui/Button'
import { Select } from '../../ui/Select'
import { getBackup, saveBackupS3, startBackup, type BackupDestination, type BackupState } from '../../data/client'
import { useUnsaved } from './unsaved'
import settingsScreen from './settingsScreen.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import styles from './Backup.module.css'

export function Backup() {
  const [state, setState] = useState<BackupState>()
  const [loadFailed, setLoadFailed] = useState(false)
  const [destination, setDestination] = useState<BackupDestination>('local')
  const [pending, setPending] = useState<'start' | 'save'>()
  const [startFailed, setStartFailed] = useState(false)
  const [saveError, setSaveError] = useState('')
  const [saved, setSaved] = useState(false)
  const [edited, setEdited] = useState(false)
  useUnsaved(edited)
  const destinationId = useId()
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
    const value = (name: string) => String(data.get(name) ?? '').trim()
    const accessKey = value('accessKey')
    const secretKey = value('secretKey')
    if ((!accessKey || !secretKey) && (accessKey || secretKey || !state?.s3?.hasCredentials)) {
      setSaveError('Enter both the access key and the secret key.')
      return
    }
    setPending('save')
    setSaveError('')
    setSaved(false)
    try {
      const result = await saveBackupS3({
        endpoint: value('endpoint'),
        region: value('region'),
        bucket: value('bucket'),
        prefix: value('prefix') || undefined,
        ...(accessKey && { accessKey, secretKey }),
      })
      form.reset()
      setState(result)
      setSaved(true)
      setEdited(false)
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
          <p className={field.fieldError}>Couldn’t check backup status.</p>
          <Button onClick={() => setLoadFailed(false)}>Retry</Button>
        </div>
      )}
      {!state && !loadFailed && <p role="status" className={hint.quietNote}>Loading backup settings…</p>}
      {state && (
        <>
          <section className={settingsScreen.settingsSection}>
            <h2 className={settingsScreen.sectionTitle}>Backup</h2>
            <label className={field.fieldLabel} htmlFor={destinationId}>Destination</label>
            <Select<BackupDestination> id={destinationId} busy={busy} value={destination} onChange={setDestination}
              options={[{ value: 'local', label: 'Local' }, { value: 's3', label: 'S3', disabled: !s3?.hasCredentials }]} />
            <div className={styles.actions}>
              <Button kind="main" busy={pending === 'start' || running} unavailable={pending === 'save' ? 'The S3 destination is being saved.' : undefined} busyLabel={pending === 'start' ? 'Starting…' : undefined} onClick={() => void start()}>Start backup</Button>
            </div>
            {startFailed ? (
              <p role="alert" className={field.fieldError}>Couldn’t start the backup. Try again.</p>
            ) : pending === 'start' ? (
              <p role="status" className={hint.quietNote}>Starting backup…</p>
            ) : run && (
              <p role={run.status === 'failed' ? 'alert' : 'status'} className={run.status === 'failed' ? field.fieldError : hint.quietNote}>
                {run.destination === 's3' ? 'S3' : 'Local'} backup {run.status}
                {run.setName && <> · {run.setName}</>}
                {run.error && <> · {run.error}</>}
                {!!run.pagesMissing && (
                  <> · {run.pagesMissing === 1 ? '1 page has' : `${run.pagesMissing} pages have`} no Markdown copy; see pages/README.md in the backup</>
                )}
              </p>
            )}
          </section>
          <form className={settingsScreen.settingsSection} aria-labelledby="s3-title" onSubmit={save} onChange={() => { setSaved(false); setEdited(true); setSaveError('') }}>
            <h2 id="s3-title" className={settingsScreen.sectionTitle}>S3-compatible storage</h2>
            <p className={hint.helpText}>{s3?.hasCredentials
              ? 'Credentials saved. Leave both keys blank to keep them.'
              : 'Save credentials to enable S3 backups.'}</p>
            {state.s3Error && <p className={field.fieldError} role="alert">{state.s3Error}</p>}
            <fieldset className={styles.storageFields} disabled={busy} key={JSON.stringify(s3)}>
              <label className={`${field.fieldLabel} ${styles.storageLabel}`}>HTTPS endpoint
                <input className={field.fieldInput} name="endpoint" type="url" pattern="https://.+" required defaultValue={s3?.endpoint} />
              </label>
              <label className={`${field.fieldLabel} ${styles.storageLabel}`}>Region
                <input className={field.fieldInput} name="region" required defaultValue={s3?.region} />
              </label>
              <label className={`${field.fieldLabel} ${styles.storageLabel}`}>Bucket
                <input className={field.fieldInput} name="bucket" required defaultValue={s3?.bucket} />
              </label>
              <label className={`${field.fieldLabel} ${styles.storageLabel}`}>Prefix (optional)
                <input className={field.fieldInput} name="prefix" defaultValue={s3?.prefix} />
              </label>
              <label className={`${field.fieldLabel} ${styles.storageLabel}`}>Access key
                <input className={field.fieldInput} name="accessKey" type="password" autoComplete="new-password" />
              </label>
              <label className={`${field.fieldLabel} ${styles.storageLabel}`}>Secret key
                <input className={field.fieldInput} name="secretKey" type="password" autoComplete="new-password" />
              </label>
            </fieldset>
            <Button type="submit" busy={pending === 'save'} busyLabel="Saving…" unavailable={busy ? 'A backup is running.' : undefined}>Save S3 destination</Button>
            {saved && <p className={hint.quietNote} role="status">S3 destination saved.</p>}
            {saveError && <p className={field.fieldError} role="alert">{saveError}</p>}
          </form>
        </>
      )}
    </>
  )
}
