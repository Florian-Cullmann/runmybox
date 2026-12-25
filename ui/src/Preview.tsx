import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Shortcuts } from './desktop/Shortcuts'
import type { WindowSnapshot } from './desktop/app'
import { Transfers, useDesktopTransfer } from './desktop/transfer'
import { ErrorNotice } from './desktop/ErrorNotice'
import { messages } from './desktop/messages'
import type { RegisteredApp } from './desktop/registry'
import { Taskbar } from './desktop/Taskbar'
import { WindowFrame } from './desktop/WindowFrame'
import { useWindows } from './desktop/windows'
import type { LayoutIssue, LayoutSession } from './session/layout'
import { Preferences, wallpaperName, type DesktopPreferences } from './desktop/preferences'
import backgrounds from './desktop/Wallpaper.module.css'
import { Language } from './i18n'
import styles from './Preview.module.css'

interface PreviewProps {
  apps: readonly RegisteredApp[]
  simulateDenied?: boolean
  account?: { user: string, signOut(): void }
  initialLanguage?: string
  layout?: LayoutSession
  layoutIssue?: LayoutIssue
}

export function Preview({ apps, simulateDenied, account, initialLanguage, layout, layoutIssue }: PreviewProps) {
  const [language, setLanguage] = useState(initialLanguage ?? 'en')
  const [preferences, setPreferences] = useState(layout?.preferences)
  const appearance = useMemo(() => ({
    preferences: preferences ?? {},
    updatePreferences(patch: Partial<DesktopPreferences>) {
      setPreferences(current => ({ ...current, ...patch }))
    },
  }), [preferences])
  const transfer = useDesktopTransfer()
  const [notice, setNotice] = useState<'externalDrop' | 'incompatible' | LayoutIssue>()
  useLayoutEffect(() => {
    if (layoutIssue) setNotice(layoutIssue)
  }, [layoutIssue])
  const strings = messages.get(language)
  const workspace = useRef<HTMLDivElement>(null)
  const [area, setArea] = useState({ width: window.innerWidth, height: window.innerHeight - 46 })

  const { windows, stack, focusedId, open, dispatch } = useWindows(area, layout?.workspace)
  useLayoutEffect(() => {
    layout?.save({ windows, stack }, preferences)
  }, [layout, windows, stack, preferences])

  useLayoutEffect(() => {
    const target = workspace.current!
    const observer = new ResizeObserver(() => {
      setArea({ width: target.clientWidth, height: target.clientHeight })
    })
    observer.observe(target)
    return () => observer.disconnect()
  }, [])

  const launchers = useRef(new Map<string, HTMLButtonElement>())

  function launch(app: RegisteredApp, button: HTMLButtonElement, initialState?: WindowSnapshot) {
    launchers.current.set(open(app, initialState), button)
  }

  useLayoutEffect(() => {
    if (account) sessionStorage.setItem('language', language)
    document.documentElement.lang = language
    document.title = account ? 'RunMyBox' : `RunMyBox · ${strings.preview}`
  }, [language, strings.preview, account])

  useLayoutEffect(() => {
    for (const [id, button] of launchers.current) {
      if (windows.some(win => win.id === id)) continue
      launchers.current.delete(id)
      if (!windows.length) button.focus()
    }
  }, [windows])

  return (
    <Preferences value={appearance}>
    <Transfers value={transfer}>
      <Language value={language}>
        <main className={styles.desktop + ' ' + backgrounds.surface}
          data-wallpaper={wallpaperName(preferences?.wallpaper)} onDragOver={event => event.preventDefault()} onDrop={event => {
          if (event.defaultPrevented) return
          event.preventDefault()
          setNotice('externalDrop')
        }}>
          <div ref={workspace} className={styles.workspace}>
            <Shortcuts apps={apps} area={area} launch={launch} notice={setNotice} />
            {windows.map(instance => (
              <WindowFrame key={instance.id} instance={instance} area={area}
                layer={stack.indexOf(instance.id) + 1} focused={focusedId === instance.id} dispatch={dispatch} />
            ))}
            {simulateDenied && <div className={styles.demo}><ErrorNotice kind="accessDenied" simulated /></div>}
          </div>
          <Taskbar account={account} apps={apps} windows={windows} focusedId={focusedId} launch={launch}
            activate={id => dispatch({ type: 'activate', id })} setLanguage={setLanguage} />
          {notice && <div role="alert" className={styles.notice}>{strings[notice]}
            <button aria-label={strings.dismiss} onClick={() => setNotice(undefined)}>×</button>
          </div>}
        </main>
      </Language>
    </Transfers>
    </Preferences>
  )
}
