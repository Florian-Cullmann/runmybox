import { useLayoutEffect, useRef, useState } from 'react'
import logo from './brand/runmybox-on-dark.svg'
import { ErrorNotice } from './desktop/ErrorNotice'
import { messages, withName } from './desktop/messages'
import { appName, type RegisteredApp } from './desktop/registry'
import { WindowFrame } from './desktop/WindowFrame'
import { useWindows } from './desktop/windows'
import { Language } from './i18n'
import styles from './Preview.module.css'

interface PreviewProps {
  apps: readonly RegisteredApp[]
  simulateDenied?: boolean
}

export function Preview({ apps, simulateDenied }: PreviewProps) {
  const [language, setLanguage] = useState('en')
  const strings = messages.get(language)
  const { windows, focusedId, open, dispatch } = useWindows()
  const lastLauncher = useRef<HTMLButtonElement>(null)
  const empty = windows.length === 0

  useLayoutEffect(() => {
    document.documentElement.lang = language
    document.title = `RunMyBox · ${strings.preview}`
  }, [language, strings.preview])

  useLayoutEffect(() => {
    if (empty) lastLauncher.current?.focus()
  }, [empty])

  return (
    <main className={styles.preview} data-empty={empty}>
      <header className={styles.top}>
        <h1>
          <img src={logo} alt="RunMyBox" width="1350" height="250" />
        </h1>
        <div className={styles.settings}>
          <p className={styles.status}>{strings.preview}</p>
          <label className={styles.language}>
            <svg width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.4" aria-hidden="true">
              <circle cx="10" cy="10" r="8" />
              <ellipse cx="10" cy="10" rx="3.5" ry="8" />
              <path d="M2 10h16" />
            </svg>
            <select aria-label={strings.language} value={language} onChange={event => setLanguage(event.target.value)}>
              {messages.languages.map(tag => (
                <option key={tag} lang={tag} value={tag}>{messages.get(tag).languageName}</option>
              ))}
            </select>
            <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
              <path d="M2 4l4 4 4-4" stroke="currentColor" strokeWidth="1.5" fill="none" />
            </svg>
          </label>
        </div>
        <div className={styles.apps} role="group" aria-label={strings.openWindow}>
          {apps.map(app => {
            const name = appName(app, language)
            return (
              <button key={app.appId} aria-label={withName(strings.openApp, name)} onClick={event => {
                lastLauncher.current = event.currentTarget
                open(app)
              }}>
                <img src={app.icon} alt="" width="32" height="32" />
                {name}
                <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
                  <path d="M8 2v12M2 8h12" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
                </svg>
              </button>
            )
          })}
        </div>
      </header>
      <Language value={language}>
        {simulateDenied && <ErrorNotice kind="accessDenied" simulated />}
        {!empty && (
          <div className={styles.windows}>
            {windows.map(instance => (
              <WindowFrame key={instance.id} instance={instance}
                focused={focusedId === instance.id} dispatch={dispatch} />
            ))}
          </div>
        )}
      </Language>
    </main>
  )
}
