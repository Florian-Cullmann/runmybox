import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { ContextMenu, type MenuOrigin } from './desktop/ContextMenu'
import { asText, Transfers, useDesktopTransfer } from './desktop/transfer'
import { ErrorNotice } from './desktop/ErrorNotice'
import { messages, withName } from './desktop/messages'
import { useNotifications } from './desktop/notifications'
import { appName, type RegisteredApp } from './desktop/registry'
import { Taskbar } from './desktop/Taskbar'
import { ClockWidget } from './desktop/widgets/ClockWidget'
import { initialClock } from './desktop/widgets/placement'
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
  const { notice, setNotice, center } = useNotifications(layoutIssue)
  const [menu, setMenu] = useState<{ origin: MenuOrigin, app: RegisteredApp }>()
  const strings = messages.get(language)
  const [background, setBackground] = useState<MenuOrigin>()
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

  function launch(app: RegisteredApp, button: HTMLButtonElement) {
    launchers.current.set(open(app), button)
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
          <div ref={workspace} className={styles.workspace} tabIndex={0} role="group" aria-label={strings.desktop}
            onContextMenu={event => {
              if (event.target !== event.currentTarget) return
              event.preventDefault()
              setBackground({ target: event.currentTarget, x: event.clientX, y: event.clientY })
            }}
            onKeyDown={event => {
              if (event.target !== event.currentTarget) return
              if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
                event.preventDefault()
                setBackground({ target: event.currentTarget, x: area.width / 2, y: area.height / 2 })
              }
            }}>
            <div className={styles.shortcuts} role="group" aria-label={strings.shortcuts}>
              {apps.map(app => {
                const name = appName(app, language)
                return (
                  <button key={app.appId} aria-label={withName(strings.openApp, name)}
                    onContextMenu={event => {
                      event.preventDefault()
                      setMenu({ app, origin: { x: event.clientX, y: event.clientY, target: event.currentTarget } })
                    }}
                    data-import=""
                    ref={transfer.bind<HTMLButtonElement>((data, button) => {
                      const text = asText(data)
                      if (text === undefined || !app.fromText) {
                        setNotice('incompatible')
                        return
                      }
                      launchers.current.set(open(app, app.fromText(text)), button)
                      setNotice(undefined)
                    })}
                    onClick={event => launch(app, event.currentTarget)}>
                    <img src={app.icon} alt="" width="40" height="40" draggable={false} />
                    {name}
                  </button>
                )
              })}
            </div>
            {preferences?.clock && <ClockWidget area={area} position={preferences.clock} onRemove={() => {
              workspace.current?.focus({ preventScroll: true })
              appearance.updatePreferences({ clock: undefined })
            }} />}
            {windows.map(instance => (
              <WindowFrame key={instance.id} instance={instance} area={area}
                layer={stack.indexOf(instance.id) + 1} focused={focusedId === instance.id} dispatch={dispatch} />
            ))}
            {simulateDenied && <div className={styles.demo}><ErrorNotice kind="accessDenied" simulated /></div>}
          </div>
          <Taskbar account={account} notifications={center} apps={apps} windows={windows} focusedId={focusedId} launch={launch}
            activate={id => dispatch({ type: 'activate', id })} setLanguage={setLanguage} />
          {background && <ContextMenu origin={background} close={() => setBackground(undefined)}
            actions={[{
              label: preferences?.clock ? strings.removeClock : strings.addClock,
              icon: <svg width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor"
                strokeWidth="1.5" aria-hidden="true"><circle cx="10" cy="10" r="8" /><path d="M10 5v5l4 2" /></svg>,
              run: () => appearance.updatePreferences({ clock: preferences?.clock ? undefined : initialClock(area) }),
            }]} />}
          {menu && <ContextMenu origin={menu.origin} close={() => setMenu(undefined)}
            actions={[{ label: withName(strings.openApp, appName(menu.app, language)),
              icon: <img alt="" src={menu.app.icon} width="18" height="18" />,
              run: () => launch(menu.app, menu.origin.target as HTMLButtonElement) }]} />}
          {notice && <div role="alert" className={styles.notice}>{strings[notice]}
            <button aria-label={strings.dismiss} onClick={() => setNotice(undefined)}>×</button>
          </div>}
        </main>
      </Language>
    </Transfers>
    </Preferences>
  )
}
