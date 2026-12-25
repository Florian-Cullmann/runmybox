import { useContext, useEffect, useRef } from 'react'
import logo from '../brand/runmybox-on-dark.svg'
import mark from '../brand/runmybox-icon.svg'
import { Language } from '../i18n'
import { Clock } from './Clock'
import { AppSearch } from './AppSearch'
import { messages, withName } from './messages'
import { appName, type RegisteredApp } from './registry'
import { SessionLock } from './SessionToken'
import { windowLabel, type WindowInstance } from './windows'
import styles from './Taskbar.module.css'

interface TaskbarProps {
  account?: { user: string, signOut(): void }
  apps: readonly RegisteredApp[]
  windows: WindowInstance[]
  focusedId?: string
  launch(app: RegisteredApp, button: HTMLButtonElement): void
  activate(id: string): void
  setLanguage(language: string): void
}

export function Taskbar({ account, apps, windows, focusedId, launch, activate, setLanguage }: TaskbarProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const lock = useContext(SessionLock)
  const tasks = useRef<HTMLDivElement>(null)

  useEffect(() => {
    tasks.current?.querySelector('[aria-current="true"]')?.scrollIntoView({ inline: 'nearest', block: 'nearest' })
  }, [focusedId])

  return (
    <nav className={styles.bar} aria-label={strings.taskbar}>
      <picture>
        <source media="(max-width: 42rem)" srcSet={mark} />
        <img src={logo} alt="RunMyBox" height="22" />
      </picture>
      <div className={styles.center}>
        <AppSearch apps={apps} launch={launch} />
        <div ref={tasks} className={styles.tasks}>
          {apps.map(app => {
            const running = windows.filter(win => win.app.appId === app.appId)
            return (running.length ? running : [undefined]).map((win, index) => {
              const label = win ? withName(strings.switchTo, windowLabel(win, language)) : appName(app, language)
              return (
                <button key={index === 0 ? app.appId : win!.id} className={styles.task}
                  title={label} aria-label={label} aria-current={win && win.id === focusedId}
                  onClick={event => win ? activate(win.id) : launch(app, event.currentTarget)}>
                  <img src={app.icon} alt="" width="26" height="26" draggable={false} />
                  {running.length > 1 && <span>{win?.number}</span>}
                </button>
              )
            })
          })}
        </div>
      </div>
      <div className={styles.tray}>
        {!account && <div className={styles.status} title={strings.preview}><span>{strings.preview}</span></div>}
        <label className={styles.language} title={strings.language}>
          <svg width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.4" aria-hidden="true">
            <circle cx="10" cy="10" r="8" />
            <ellipse cx="10" cy="10" rx="3.5" ry="8" />
            <path d="M2 10h16" />
          </svg>
          <span aria-hidden="true">{language}</span>
          <select aria-label={strings.language} value={language} onChange={event => setLanguage(event.target.value)}>
            {messages.languages.map(tag => (
              <option key={tag} lang={tag} value={tag}>{messages.get(tag).languageName}</option>
            ))}
          </select>
        </label>
        <Clock language={language} />
        {lock && <button className={styles.account} type="button" aria-label={strings.lock} title={strings.lock}
          onClick={() => { if (window.confirm(strings.confirmLock)) lock() }}>
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <rect x="4.5" y="10" width="15" height="11" rx="3" />
            <path d="M7.5 10V7a4.5 4.5 0 0 1 9 0v3M12 14.5v2" />
          </svg>
        </button>}
        {account && <button className={styles.account} type="button" aria-label={strings.signOut}
          title={`${account.user} · ${strings.signOut}`}
          onClick={() => { if (window.confirm(strings.confirmSignOut)) account.signOut() }}>
          <span>{account.user}</span>
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="M10 4H4v16h6M10 12h11m-5-5 5 5-5 5" />
          </svg>
        </button>}
      </div>
    </nav>
  )
}
