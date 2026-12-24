import { useLayoutEffect, useRef, useState } from 'react'
import { ErrorNotice } from './desktop/ErrorNotice'
import { messages, withName } from './desktop/messages'
import { appName, type RegisteredApp } from './desktop/registry'
import { Taskbar } from './desktop/Taskbar'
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
  const launchers = useRef(new Map<string, HTMLButtonElement>())

  function launch(app: RegisteredApp, button: HTMLButtonElement) {
    launchers.current.set(open(app), button)
  }

  useLayoutEffect(() => {
    document.documentElement.lang = language
    document.title = `RunMyBox · ${strings.preview}`
  }, [language, strings.preview])

  useLayoutEffect(() => {
    for (const [id, button] of launchers.current) {
      if (windows.some(win => win.id === id)) continue
      launchers.current.delete(id)
      if (!windows.length) button.focus()
    }
  }, [windows])

  return (
    <Language value={language}>
      <main className={styles.desktop}>
        <div className={styles.workspace}>
          <div className={styles.shortcuts} role="group" aria-label={strings.shortcuts}>
            {apps.map(app => {
              const name = appName(app, language)
              return (
                <button key={app.appId} aria-label={withName(strings.openApp, name)}
                  onClick={event => launch(app, event.currentTarget)}>
                  <img src={app.icon} alt="" width="40" height="40" draggable={false} />
                  {name}
                </button>
              )
            })}
          </div>
          <div className={styles.area}>
            {simulateDenied && <ErrorNotice kind="accessDenied" simulated />}
            <div className={styles.windows}>
              {windows.map(instance => (
                <WindowFrame key={instance.id} instance={instance}
                  focused={focusedId === instance.id} dispatch={dispatch} />
              ))}
            </div>
          </div>
        </div>
        <Taskbar apps={apps} windows={windows} focusedId={focusedId} launch={launch}
          activate={id => dispatch({ type: 'activate', id })} setLanguage={setLanguage} />
      </main>
    </Language>
  )
}
