import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createMessages } from '../i18n'
import logo from '../brand/runmybox-on-dark.svg'
import { messages as desktop } from '../desktop/messages'
import english from './locales/en.json'
import styles from './SignIn.module.css'

const messages = createMessages(english, import.meta.glob('./locales/*.json', {
  eager: true, import: 'default',
}))

type Issue = 'expired' | 'denied' | 'failed' | 'limited' | 'stale' | 'unavailable' | 'signOutFailed'

export function SignIn({ token, issue, retry }: { token?: string, issue?: Issue, retry?: () => void }) {
  const [language, setLanguage] = useState(sessionStorage.getItem('language') ?? 'en')
  const [visible, setVisible] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(issue)
  const password = useRef<HTMLInputElement>(null)
  const strings = messages.get(language)

  useEffect(() => {
    document.title = strings.title + ' · RunMyBox'
    document.documentElement.lang = language
  }, [strings, language])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !token) return
    const input = new FormData(event.currentTarget)
    setBusy(true)
    setError(undefined)
    try {
      const result = await fetch('/api/v1/session', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token },
        body: JSON.stringify({ username: input.get('username'), password: input.get('password') }),
        signal: AbortSignal.timeout(10000),
      })
      if (result.ok) {
        location.replace('/')
        return
      }
      setError(result.status === 401 ? 'failed' : result.status === 429 ? 'limited'
        : result.status === 403 ? 'stale' : 'unavailable')
    } catch {
      setError('unavailable')
    }
    setBusy(false)
    setVisible(false)
    if (password.current) {
      password.current.value = ''
      password.current.focus()
    }
  }

  return (
    <main className={styles.screen}>
      <section className={styles.panel} aria-label={strings.title}>
        <img className={styles.logo} src={logo} alt="RunMyBox" />
        {error && <p role="alert">{strings[error]}</p>}
        {token && error !== 'stale' ? (
          <form onSubmit={submit} method="post">
            <label>{strings.username}
              <input autoFocus required autoComplete="username" name="username" maxLength={128}
                autoCapitalize="none" spellCheck={false} />
            </label>
            <div className={styles.password}>
              <label>{strings.password}
                <input required ref={password} autoComplete="current-password" name="password" maxLength={512}
                  type={visible ? 'text' : 'password'} />
              </label>
              <button type="button" className={styles.eye} aria-label={visible ? strings.hide : strings.show}
                onClick={() => setVisible(!visible)}>
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true">
                  <path d="M2 12Q12 -3 22 12Q12 27 2 12Z" />
                  <circle cx="12" cy="12" r="3" />
                  {visible && <path d="M3 3l18 18" />}
                </svg>
              </button>
            </div>
            <button type="submit" className={styles.primary} disabled={busy}>
              {busy ? strings.busy : strings.title}
            </button>
          </form>
        ) : <button className={styles.primary} onClick={retry ?? (() => location.reload())}>
          {retry ? strings.retry : strings.reload}
        </button>}
      </section>
      <select className={styles.language} aria-label={desktop.get(language).language} value={language}
        onChange={event => {
          sessionStorage.setItem('language', event.target.value)
          setLanguage(event.target.value)
        }}>
        {desktop.languages.map(tag => <option key={tag} value={tag}>{desktop.get(tag).languageName}</option>)}
      </select>
    </main>
  )
}
