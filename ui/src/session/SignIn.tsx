import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createMessages } from '../i18n'
import { Clock } from '../desktop/Clock'
import logo from '../brand/runmybox-on-dark.svg'
import { messages as desktop } from '../desktop/messages'
import { channelName, endpoint, leaveDesktop } from './access'
import english from './locales/en.json'
import styles from './SignIn.module.css'

const messages = createMessages(english, import.meta.glob('./locales/*.json', {
  eager: true, import: 'default',
}))

type Issue = 'expired' | 'denied' | 'failed' | 'limited' | 'stale' | 'unavailable' | 'signOutFailed' | 'lockFailed' | 'unlockFailed'
  | 'setupFailed' | 'setupExpired' | 'setupInvalid' | 'setupClosed'

interface SignInProps {
  token?: string
  locked?: boolean
  setup?: boolean
  issue?: Issue
  retry?: () => void
}

export function SignIn({ token, locked, setup, issue, retry }: SignInProps) {
  const [language, setLanguage] = useState(() => {
    const saved = sessionStorage.getItem('language')
    return saved && desktop.languages.includes(saved) ? saved : 'en'
  })
  const [visible, setVisible] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(issue)
  const password = useRef<HTMLInputElement>(null)
  const code = useRef<HTMLInputElement>(null)
  const channel = useRef<BroadcastChannel | null>(null)
  const strings = messages.get(language)
  const title = setup ? strings.setupTitle : locked ? strings.locked : strings.title

  useEffect(() => {
    document.title = title + ' · RunMyBox'
    document.documentElement.lang = language
  }, [title, language])

  useEffect(() => {
    if (!token) return
    const tabs = new BroadcastChannel(channelName)
    channel.current = tabs
    tabs.onmessage = event => {
      if (event.data === 'signed-in') location.replace('/')
      if (event.data === 'locked' || event.data === 'signed-out') location.replace('/login')
    }
    function clearPassword() {
      if (password.current) password.current.value = ''
      if (code.current) code.current.value = ''
    }
    function restorePage(event: PageTransitionEvent) {
      if (event.persisted) location.reload()
    }
    window.addEventListener('pagehide', clearPassword)
    window.addEventListener('pageshow', restorePage)
    return () => {
      tabs.close()
      window.removeEventListener('pagehide', clearPassword)
      window.removeEventListener('pageshow', restorePage)
    }
  }, [token])

  async function signOut() {
    if (busy || !token) return
    setBusy(true)
    setVisible(false)
    if (password.current) password.current.value = ''
    try {
      await leaveDesktop('signOut', token, channel.current)
    } catch {
      setError('signOutFailed')
      setBusy(false)
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !token) return
    const input = new FormData(event.currentTarget)
    if (code.current) code.current.value = ''
    setBusy(true)
    setError(undefined)
    setVisible(false)
    if (password.current) password.current.value = ''
    try {
      const result = await fetch(setup ? endpoint + '/setup' : locked ? endpoint + '/unlock' : endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token },
        body: JSON.stringify({
          username: locked ? undefined : input.get('username'), password: input.get('password'),
          code: setup ? input.get('code') : undefined,
        }),
        signal: AbortSignal.timeout(10000),
      })
      if (result.ok) {
        channel.current?.postMessage('signed-in')
        location.replace('/')
        return
      }
      if (setup && result.status === 400) setError('setupInvalid')
      else if (setup && result.status === 401) setError('setupFailed')
      else if (setup && result.status === 409) setError('setupClosed')
      else if (setup && result.status === 410) setError('setupExpired')
      else setError(result.status === 401 ? (locked ? 'unlockFailed' : 'failed') : result.status === 429 ? 'limited'
        : result.status === 403 ? 'stale' : 'unavailable')
    } catch {
      setError('unavailable')
    }
    setBusy(false)
    if (setup) code.current?.focus()
    else password.current?.focus()
  }

  const canSignIn = token && error !== 'stale' && error !== 'setupExpired' && error !== 'setupClosed'
  const action = busy ? strings.busy : setup ? strings.setup : locked ? strings.unlock : title
  const locale = desktop.get(language)

  return (
    <main className={styles.screen}>
      <Clock language={language} showDate />
      <section className={styles.account} data-setup={setup} aria-label={title}>
        {locked || setup ? <h1 className={styles.locked}>{title}</h1> : <div className={styles.avatar} aria-hidden="true" />}
        {canSignIn && (
          <form onSubmit={submit} method="post" aria-busy={busy}>
            {setup && <>
              <p>{strings.setupTrust}</p>
              <div className={styles.field}>
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M12 2 4 5v6c0 5 4 9 8 11 4-2 8-6 8-11V5Z M8.5 12l2.5 2.5 5-5" />
                </svg>
                <input required autoFocus ref={code} type="password" autoComplete="one-time-code" name="code"
                  aria-label={strings.setupCode} placeholder={strings.setupCode} maxLength={128}
                  autoCapitalize="none" spellCheck={false} readOnly={busy} />
              </div>
            </>}
            {!locked && <div className={styles.field}>
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <circle cx="12" cy="8" r="4" />
                <path d="M4.5 21v-1a7.5 5 0 0 1 15 0v1" />
              </svg>
              <input required autoFocus={!setup} autoComplete="username" name="username" maxLength={setup ? 32 : 128}
                aria-label={strings.username} placeholder={strings.username} autoCapitalize="none" spellCheck={false} />
            </div>}
            <div className={styles.field}>
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <rect x="4.5" y="10" width="15" height="11" rx="3" />
                <path d="M7.5 10V7a4.5 4.5 0 0 1 9 0v3M12 14.5v2" />
              </svg>
              <input required ref={password} autoFocus={locked} readOnly={busy} autoComplete={setup ? 'new-password' : 'current-password'}
                name="password" maxLength={512} minLength={setup ? 15 : undefined}
                aria-label={strings.password} placeholder={strings.password} type={visible ? 'text' : 'password'} />
              <button type="button" className={styles.eye} aria-label={visible ? strings.hide : strings.show}
                title={visible ? strings.hide : strings.show} onClick={() => setVisible(!visible)}>
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M2 12Q12 -3 22 12Q12 27 2 12Z" />
                  <circle cx="12" cy="12" r="3" />
                  {visible && <path d="M3 3l18 18" />}
                </svg>
              </button>
              {!setup && <button type="submit" className={styles.submit} disabled={busy} aria-label={action} title={action}>
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  {busy ? <path d="M20 12a8 8 0 1 1-8-8" /> : <path d="M5 12h14m-6-6 6 6-6 6" />}
                </svg>
              </button>}
            </div>
            {setup && <>
              <p>{strings.setupHint}</p>
              <button type="submit" className={styles.create} disabled={busy}>{action}</button>
            </>}
          </form>
        )}
        {error && <p role="alert">{strings[error]}</p>}
        {locked && canSignIn && <button className={styles.retry} disabled={busy} onClick={signOut}>{locale.signOut}</button>}
        {!canSignIn && <button className={styles.retry} onClick={retry ?? (() => location.reload())}>
          {retry ? (issue === 'lockFailed' ? strings.retryLock : strings.retry) : strings.reload}
        </button>}
      </section>
      <footer>
        <img src={logo} alt="RunMyBox" height="25" />
        <label className={styles.language}>
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="12" cy="12" r="9.5" />
            <ellipse cx="12" cy="12" rx="4" ry="9.5" />
            <path d="M2.5 12h19" />
          </svg>
          <span aria-hidden="true">{locale.languageName}</span>
          <svg viewBox="0 0 12 12" aria-hidden="true"><path d="m2 8 4-4 4 4" /></svg>
          <select aria-label={locale.language} value={language} onChange={event => {
            sessionStorage.setItem('language', event.target.value)
            setLanguage(event.target.value)
          }}>
            {desktop.languages.map(tag => <option key={tag} lang={tag} value={tag}>{desktop.get(tag).languageName}</option>)}
          </select>
        </label>
      </footer>
    </main>
  )
}
