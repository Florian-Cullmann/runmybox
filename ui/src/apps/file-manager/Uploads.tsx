import { useCallback, useContext, useEffect, useId, useImperativeHandle, useMemo, useRef, useState, type Ref } from 'react'
import { createMessages, Language } from '../../i18n'
import { refreshFiles, uploadProblem } from './server'
import { sendUpload, uploadClient, UploadError, type UploadBatch, type UploadReason } from './uploadClient'
import english from './upload-locales/en.json'
import styles from './Uploads.module.css'

const messages = createMessages(english, import.meta.glob('./upload-locales/*.json', { eager: true, import: 'default' }))

type Reason = ReturnType<typeof uploadProblem> | UploadReason
export interface UploadControls { start(files: File[]): void }

interface UploadProps {
  share: string
  folder?: string
  uploadMiB?: number
  token: string
  ref: Ref<UploadControls>
}

export function Uploads({ share, folder, uploadMiB = 1, token, ref }: UploadProps) {
  const t = messages.get(useContext(Language))
  const client = useMemo(() => uploadClient({ share, folder }, token), [share, folder, token])
  const input = useRef<HTMLInputElement>(null)
  const browse = useRef<HTMLButtonElement>(null)
  const confirmation = useRef<HTMLButtonElement>(null)
  const selection = useRef<string>(undefined)
  const current = useRef<AbortController>(null)
  const lookup = useRef<AbortController>(null)
  const [pending, setPending] = useState<UploadBatch[]>([])
  const [confirm, setConfirm] = useState<string>()
  const [busy, setBusy] = useState<'upload' | 'discard'>()
  const [progress, setProgress] = useState(0)
  const [notice, setNotice] = useState<'done' | 'paused' | 'discarded'>()
  const [error, setError] = useState<Reason>()
  const [lookupError, setLookupError] = useState<Reason>()
  const title = useId()
  const hint = useId()

  const refresh = useCallback(async () => {
    lookup.current?.abort()
    const controller = new AbortController()
    lookup.current = controller
    try {
      const batches = await client.list(controller.signal)
      if (!controller.signal.aborted) {
        setPending(batches)
        setLookupError(undefined)
      }
    } catch (reason) {
      if (!controller.signal.aborted) setLookupError(uploadProblem(reason))
    }
  }, [client])

  useEffect(() => {
    const reload = () => { void refresh() }
    reload()
    window.addEventListener('focus', reload)
    window.addEventListener('online', reload)
    return () => {
      window.removeEventListener('focus', reload)
      window.removeEventListener('online', reload)
      lookup.current?.abort()
      const active = current.current
      current.current = null
      active?.abort()
    }
  }, [refresh])
  useEffect(() => { if (confirm) confirmation.current?.focus() }, [confirm])

  function closeConfirm() {
    setConfirm(undefined)
    browse.current?.focus()
  }

  async function run(action: 'upload' | 'discard', work: (signal: AbortSignal) => Promise<unknown>) {
    if (current.current) return
    const controller = new AbortController()
    current.current = controller
    setBusy(action)
    setProgress(0)
    setError(undefined)
    setNotice(undefined)
    closeConfirm()
    try {
      await work(controller.signal)
      if (current.current === controller) setNotice(action === 'upload' ? 'done' : 'discarded')
    } catch (reason) {
      if (current.current !== controller) return
      if (controller.signal.aborted) setNotice('paused')
      else setError(reason instanceof UploadError ? reason.reason : uploadProblem(reason))
    } finally {
      // A response may be lost after the server published a completed file.
      refreshFiles()
      if (current.current === controller) {
        current.current = null
        setBusy(undefined)
        void refresh()
      }
    }
  }

  function start(files: File[], resume?: string) {
    if (!files.length) return
    void run('upload', signal => sendUpload(client, files, signal, batch => {
      if (signal.aborted) return
      const size = batch.files.reduce((sum, file) => sum + file.size, 0)
      const received = batch.files.reduce((sum, file) => sum + file.received, 0)
      setProgress(size ? received / size : 0)
    }, resume, uploadMiB))
  }
  useImperativeHandle(ref, () => ({ start: files => start(files) }))

  function choose(resume?: string) {
    selection.current = resume
    input.current?.click()
  }
  const problem = error ?? lookupError

  return <section className={styles.uploads} onKeyDown={event => {
    event.stopPropagation()
    if (event.key === 'Escape' && confirm) closeConfirm()
  }}>
    <input type="file" ref={input} hidden multiple onChange={event => {
      const files = Array.from(event.currentTarget.files ?? [])
      event.currentTarget.value = ''
      start(files, selection.current)
    }} />
    <div className={styles.actions}>
      <button ref={browse} disabled={!!busy} onClick={() => choose()}>{t.upload}</button>
      {busy === 'upload' && <>
        <progress value={progress} max={1} aria-label={t.inProgress} />
        <button onClick={() => current.current?.abort()}>{t.pause}</button>
      </>}
      {notice && <span role="status">{t[notice]}</span>}
    </div>
    {problem && <div className={styles.actions}>
      <span role="alert">{t[problem].replace('{limit}', String(uploadMiB))}</span>
      <button disabled={!!busy} onClick={() => { setError(undefined); void refresh() }}>{t.refresh}</button>
    </div>}
    {!busy && pending.map(batch => <div key={batch.id} className={styles.pending}>
      <strong>{t.pending}</strong>
      <span className={styles.names}>{batch.files.filter(file => !file.done).map(file => file.name).join(', ')}</span>
      {batch.changed && <span>{t.uploadDestinationChanged}</span>}
      <div className={styles.actions}>
        {!batch.changed && <button onClick={() => setConfirm(batch.id)}>{t.resume}</button>}
        <button onClick={() => { void run('discard', signal => client.discard(batch.id, signal)) }}>{t.discard}</button>
      </div>
      {confirm === batch.id && <div role="dialog" aria-labelledby={title} aria-describedby={hint} className={styles.confirm}>
        <strong id={title}>{t.confirm}</strong>
        <p id={hint}>{t.pickOriginals}</p>
        <div className={styles.actions}>
          <button ref={confirmation} onClick={() => choose(batch.id)}>{t.choose}</button>
          <button onClick={closeConfirm}>{t.cancel}</button>
        </div>
      </div>}
    </div>)}
  </section>
}
