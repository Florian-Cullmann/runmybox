import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Shortcuts } from './desktop/Shortcuts'
import { OpenSibling, type WindowSnapshot } from './desktop/app'
import { Transfers, useDesktopTransfer } from './desktop/transfer'
import { ErrorNotice } from './desktop/ErrorNotice'
import { ContextMenu, type MenuOrigin } from './desktop/ContextMenu'
import { messages } from './desktop/messages'
import type { RegisteredApp } from './desktop/registry'
import { Health, useHealth } from './desktop/health'
import { noticeText, useNotifications } from './desktop/notifications'
import { Apps } from './desktop/phone/Apps'
import { PhoneView, usePhoneView } from './desktop/phone/view'
import { Taskbar } from './desktop/Taskbar'
import { ClockWidget } from './desktop/widgets/ClockWidget'
import { initialClock, visibleClockBounds } from './desktop/widgets/placement'
import { WindowFrame } from './desktop/WindowFrame'
import { useWindows } from './desktop/windows'
import type { LayoutIssue, LayoutSession } from './session/layout'
import { Preferences, themeName, wallpaperName, type DesktopPreferences } from './desktop/preferences'
import './desktop/theme.css'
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
  // Context menus render into document.body, outside the desktop element.
  useLayoutEffect(() => {
    const root = document.documentElement
    root.dataset.theme = themeName(preferences?.theme)
    return () => { delete root.dataset.theme }
  }, [preferences?.theme])

  const appearance = useMemo(() => ({
    preferences: preferences ?? {},
    updatePreferences(patch: Partial<DesktopPreferences>) {
      setPreferences(current => ({ ...current, ...patch }))
    },
  }), [preferences])
  const transfer = useDesktopTransfer()
  const health = useHealth(layout?.canMonitor)
  const { notice, setNotice, center } = useNotifications(layoutIssue, preferences?.muteHealth ? undefined : health.view)
  const strings = messages.get(language)
  const [background, setBackground] = useState<MenuOrigin>()
  const workspace = useRef<HTMLDivElement>(null)
  const [area, setArea] = useState({ width: window.innerWidth, height: window.innerHeight - 46 })
  const { phone, switching, showApps, resume } = usePhoneView()

  const { windows, stack, focusedId, open, dispatch } = useWindows(area, layout?.workspace)
  useLayoutEffect(() => {
    if (phone) setBackground(undefined)
  }, [phone])

  // An active phone window hides the entire launcher, including the bell.
  // New messages still need an unread badge when the user returns to Apps.
  const { open: centerOpen, setOpen: setCenterOpen } = center
  useLayoutEffect(() => {
    if (phone && focusedId && !switching && centerOpen) setCenterOpen(false)
  }, [phone, focusedId, switching, centerOpen, setCenterOpen])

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
        <main className={styles.desktop + ' ' + backgrounds.surface} data-phone={phone || undefined}
          data-wallpaper={wallpaperName(preferences?.wallpaper)} onDragOver={event => event.preventDefault()} onDrop={event => {
          if (event.defaultPrevented) return
          event.preventDefault()
          setNotice('externalDrop')
        }}>
          <div ref={workspace} className={styles.workspace} tabIndex={phone ? undefined : 0} role="group" aria-label={strings.desktop}
            onContextMenu={event => {
              const emptyLayer = event.target instanceof HTMLElement && event.target.hasAttribute('data-shortcut-layer')
              if (phone || (event.target !== event.currentTarget && !emptyLayer)) return
              event.preventDefault()
              setBackground({ target: event.currentTarget, x: event.clientX, y: event.clientY })
            }}
            onKeyDown={event => {
              if (phone || event.target !== event.currentTarget) return
              if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
                event.preventDefault()
                setBackground({ target: event.currentTarget, x: area.width / 2, y: area.height / 2 })
              }
            }}>
            {phone ? (switching || !focusedId) && (
              <Apps account={account} notifications={center} apps={apps} windows={windows} focusedId={focusedId}
                launch={app => { open(app); resume() }}
                activate={id => { dispatch({ type: 'activate', id }); resume() }} setLanguage={setLanguage} />
            ) : <>
              <Shortcuts apps={apps} area={area} launch={launch} notice={setNotice}
                reserved={preferences?.clock && visibleClockBounds(area, preferences.clock)} />
              {preferences?.clock && <ClockWidget area={area} position={preferences.clock} onRemove={() => {
                workspace.current?.focus({ preventScroll: true })
                appearance.updatePreferences({ clock: undefined })
              }} />}
            </>}
            <Health value={health}>
              <PhoneView value={phone}>
                {windows.map(instance => (
                  <OpenSibling key={instance.id} value={initial => open(instance.app, initial)}>
                    <WindowFrame instance={instance} area={area} showApps={phone ? showApps : undefined}
                      layer={stack.indexOf(instance.id) + 1} focused={!switching && focusedId === instance.id} dispatch={dispatch} />
                  </OpenSibling>
                ))}
              </PhoneView>
            </Health>
            {simulateDenied && <div className={styles.demo}><ErrorNotice kind="accessDenied" simulated /></div>}
          </div>
          {!phone && <Taskbar account={account} notifications={center} apps={apps} windows={windows} focusedId={focusedId} launch={launch}
            activate={id => dispatch({ type: 'activate', id })} setLanguage={setLanguage} />}
          {!phone && background && <ContextMenu origin={background} close={() => setBackground(undefined)}
            actions={[{
              label: preferences?.clock ? strings.removeClock : strings.addClock,
              icon: <svg width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor"
                strokeWidth="1.5" aria-hidden="true"><circle cx="10" cy="10" r="8" /><path d="M10 5v5l4 2" /></svg>,
              run: () => appearance.updatePreferences({ clock: preferences?.clock ? undefined : initialClock(area) }),
            }]} />}
          {notice && <div role="alert" className={styles.notice}>{noticeText(language, notice).banner}
            <button aria-label={strings.dismiss} onClick={() => setNotice(undefined)}>×</button>
          </div>}
        </main>
      </Language>
    </Transfers>
    </Preferences>
  )
}
