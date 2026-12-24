import { useLayoutEffect, useRef } from 'react'
import logo from './brand/runmybox-on-dark.svg'
import type { RegisteredApp } from './desktop/registry'
import { WindowFrame } from './desktop/WindowFrame'
import { useWindows } from './desktop/windows'
import styles from './Preview.module.css'

export function Preview({ apps }: { apps: readonly RegisteredApp[] }) {
  const { windows, focusedId, open, dispatch } = useWindows()
  const lastLauncher = useRef<HTMLButtonElement>(null)
  const empty = windows.length === 0

  useLayoutEffect(() => {
    if (empty) lastLauncher.current?.focus()
  }, [empty])

  return (
    <main className={styles.preview} data-empty={empty}>
      <header className={styles.top}>
        <h1>
          <img src={logo} alt="RunMyBox" width="1350" height="250" />
        </h1>
        <p className={styles.status}>Local UI preview</p>
        <div className={styles.apps} role="group" aria-label="Open a new window">
          {apps.map(app => (
            <button key={app.appId} aria-label={`Open ${app.englishName}`} onClick={event => {
              lastLauncher.current = event.currentTarget
              open(app)
            }}>
              <img src={app.icon} alt="" width="32" height="32" />
              {app.englishName}
              <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
                <path d="M8 2v12M2 8h12" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
              </svg>
            </button>
          ))}
        </div>
      </header>
      {!empty && (
        <div className={styles.windows}>
          {windows.map(instance => (
            <WindowFrame key={instance.id} instance={instance}
              focused={focusedId === instance.id} dispatch={dispatch} />
          ))}
        </div>
      )}
    </main>
  )
}
