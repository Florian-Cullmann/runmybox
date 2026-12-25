import { useContext, useId, useRef, useState, type FormEvent } from 'react'
import { Language } from '../../../i18n'
import { expires, messages, sharingChanged, type Scope } from '../../../sharing/messages'
import { Icon } from '../Icon'
import { problem, request } from '../server'
import type { Entry } from '../workspace'
import styles from '../Window.module.css'
import link from './ShareLink.module.css'

export function ShareButton({ target, disabled, open }: {
  target?: Entry, disabled: boolean, open(item: Entry): void
}) {
  const t = messages.get(useContext(Language))
  const label = target?.kind === 'folder' ? t.shareFolder : t.shareFile
  return <button data-sharing="" aria-label={label} title={label} disabled={disabled || !target?.server || !!target.problem}
    onClick={() => target && open(target)}><Icon name="link" /><span>{label}</span></button>
}

type Review = Scope & { token: string }
type Failure = 'failed' | 'stale' | 'invalid' | 'full' | 'disabled'

export function ShareLink({ item, token, enabled, close }: {
  item: Entry, token: string, enabled: boolean, close(): void
}) {
  const language = useContext(Language)
  const t = messages.get(language)
  const title = useId()
  const description = useId()
  const password = useRef<HTMLInputElement>(null)
  const [review, setReview] = useState<Review>()
  const [url, setURL] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Failure>()
  const upload = item.kind === 'folder'
  const mode = upload ? 'upload' : 'read'

  async function send(action: 'review' | 'confirm' | 'cancel', input: object) {
    if (busy) return
    setBusy(true)
    try {
      const response = await request('links/' + action, token, AbortSignal.timeout(10000), input)
      if (action === 'review') setReview(await response.json())
      if (action === 'cancel') close()
      if (action === 'confirm') {
        const { secret } = await response.json()
        setURL(location.origin + '/guest#' + review!.mode + '.' + secret)
        setReview(undefined)
      }
    } catch (reason) {
      const code = problem(reason)
      setError(code === 'invalid' ? 'invalid' : code === 'forbidden' ? 'disabled' :
        code === 'insufficientSpace' ? 'full' : code === 'offline' ? 'failed' : 'stale')
    } finally {
      if (action === 'confirm') window.dispatchEvent(new Event(sharingChanged))
      setBusy(false)
    }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const { share, folder, revision } = item.server!
    const target = upload ? { mode, share, folder } : { mode, share, folder, revision, id: item.id, name: item.name }
    const minutes = Number(new FormData(event.currentTarget).get('minutes'))
    const field = password.current!
    void send('review', { target, minutes, password: field.value })
    field.value = ''
  }

  function dismiss() {
    if (busy) return
    if (review && !error && enabled) void send('cancel', { token: review.token })
    else close()
  }

  const failure = enabled ? error : 'disabled'
  const className = styles.rename + ' ' + link.dialog
  return <div className={styles.overlay} onKeyDown={event => {
    if (event.key === 'Escape') { event.preventDefault(); dismiss() }
  }}>
    {failure ? <div key="failure" className={className} role="dialog" aria-labelledby={title}>
      <h3 id={title}><Icon name="link" />{t.title}</h3>
      <p role="alert">{t[failure]}</p>
      <div><button autoFocus onClick={close}>{t.close}</button></div>
    </div> : url ? <div key="issued" className={className} role="dialog" aria-labelledby={title}>
      <h3 id={title}><Icon name="link" />{t.link}</h3>
      <input autoFocus readOnly spellCheck={false} aria-label={t.link} value={url}
        onFocus={event => event.currentTarget.select()} />
      <p>{t.issued}</p>
      <div><button onClick={close}>{t.close}</button></div>
    </div> : review ? <div key="review" className={className} role="alertdialog" aria-labelledby={title} aria-describedby={description}>
      <h3 id={title}><Icon name="link" />{t.question}</h3>
      <section id={description}>
        <strong>{review.path}</strong>
        <p>{t[review.mode]} · {expires(language, review.expiresAt)}</p>
        <p>{review.mode === 'upload' ? t.uploadScope : t.readScope}</p>
      </section>
      <div>
        <button autoFocus disabled={busy} onClick={dismiss}>{t.cancel}</button>
        <button type="submit" disabled={busy} onClick={() => void send('confirm', { token: review.token })}>{t.confirm}</button>
      </div>
    </div> : <form key="request" className={className} role="dialog" aria-labelledby={title} onSubmit={submit}>
      <h3 id={title}><Icon name="link" />{upload ? t.shareFolder : t.shareFile}</h3>
      <strong>{item.name}</strong>
      <label>{t.password}
        <input ref={password} autoFocus autoComplete="new-password" type="password" minLength={15}
          required maxLength={512} aria-describedby={description} disabled={busy} />
      </label>
      <p id={description}>{t.passwordHint}</p>
      <label>{t.lifetime}
        <select name="minutes" defaultValue="60" disabled={busy}>
          <option value="1">{t.minute}</option><option value="60">{t.hour}</option>
          <option value="1440">{t.day}</option><option value="10080">{t.week}</option>
        </select>
      </label>
      <div>
        <button type="button" disabled={busy} onClick={dismiss}>{t.cancel}</button>
        <button type="submit" disabled={busy}>{t.review}</button>
      </div>
    </form>}
  </div>
}
