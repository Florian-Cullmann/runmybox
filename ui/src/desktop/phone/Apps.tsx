import { useContext, useLayoutEffect, useRef } from 'react'
import mark from '../../brand/runmybox-icon.svg'
import logo from '../../brand/runmybox-on-dark.svg'
import { Language } from '../../i18n'
import { messages, withName } from '../messages'
import { NotificationCenter, type NotificationCenterProps } from '../NotificationCenter'
import { SessionControls } from '../SessionControls'
import { appName, type RegisteredApp } from '../registry'
import { windowLabel, type WindowInstance } from '../windows'
import styles from './Apps.module.css'

interface AppsProps {
  notifications: NotificationCenterProps
  account?: { user: string, signOut(): void }
  apps: readonly RegisteredApp[]
  windows: WindowInstance[]
  focusedId?: string
  launch(app: RegisteredApp): void
  activate(id: string): void
  setLanguage(language: string): void
}

export function Apps({ account, notifications, apps, windows, focusedId, launch, activate, setLanguage }: AppsProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const home = useRef<HTMLElement>(null)
  useLayoutEffect(() => { home.current?.focus() }, [])
  return (
    <nav ref={home} className={styles.home} aria-label={strings.apps} tabIndex={-1}>
      <header>
        <picture>
          {account && <source media="(max-width: 32rem)" srcSet={mark} />}
          <img src={logo} alt="RunMyBox" height="24" />
        </picture>
        <select aria-label={strings.language} value={language} onChange={event => setLanguage(event.target.value)}>
          {messages.languages.map(tag => (
            <option key={tag} lang={tag} value={tag}>{messages.get(tag).languageName}</option>
          ))}
        </select>
        <NotificationCenter {...notifications} />
        <SessionControls account={account} className={styles.account} />
      </header>
      <div className={styles.content}>
        <div>
          <h2>{strings.apps}</h2>
          <div className={styles.grid}>
            {apps.map(app => {
              const name = appName(app, language)
              return <button key={app.appId} aria-label={withName(strings.openApp, name)} onClick={() => launch(app)}>
                <img src={app.icon} alt="" width="56" height="56" />
                {name}
              </button>
            })}
          </div>
        </div>
        {windows.length > 0 && <div>
          <h2>{strings.openWindows}</h2>
          <div className={styles.windows}>
            {windows.map(win => {
              const label = windowLabel(win, language)
              return <button key={win.id} aria-label={withName(strings.switchTo, label)}
                aria-current={win.id === focusedId} onClick={() => activate(win.id)}>
                <img src={win.app.icon} alt="" width="30" height="30" />
                <span>{label}</span>
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" aria-hidden="true">
                  <path d="m6 3 6 6-6 6" strokeWidth="1.8" />
                </svg>
              </button>
            })}
          </div>
        </div>}
      </div>
    </nav>
  )
}
