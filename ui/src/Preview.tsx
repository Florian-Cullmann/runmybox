import { useLayoutEffect, useRef, useState } from 'react'
import { ContextMenu, type MenuOrigin } from './desktop/ContextMenu'
import { asText, Transfers, useDesktopTransfer } from './desktop/transfer'
import { ErrorNotice } from './desktop/ErrorNotice'
import { messages, withName } from './desktop/messages'
import { Apps } from './desktop/phone/Apps'
import { PhoneView, usePhoneView } from './desktop/phone/view'
import { appName, type RegisteredApp } from './desktop/registry'
import { Taskbar } from './desktop/Taskbar'
import { WindowFrame } from './desktop/WindowFrame'
import { useWindows } from './desktop/windows'
import type { LayoutIssue, LayoutSession } from './session/layout'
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
  const transfer = useDesktopTransfer()
  const [notice, setNotice] = useState<'externalDrop' | 'incompatible' | LayoutIssue>()
  useLayoutEffect(() => {
    if (layoutIssue) setNotice(layoutIssue)
  }, [layoutIssue])
  const [menu, setMenu] = useState<{ origin: MenuOrigin, app: RegisteredApp }>()
  const strings = messages.get(language)
  const workspace = useRef<HTMLDivElement>(null)
  const [area, setArea] = useState({ width: window.innerWidth, height: window.innerHeight - 46 })
  const { phone, switching, showApps, resume } = usePhoneView()

  const { windows, stack, focusedId, open, dispatch } = useWindows(area, layout?.workspace)
  useLayoutEffect(() => {
    if (phone) setMenu(undefined)
  }, [phone])
  useLayoutEffect(() => {
    layout?.save({ windows, stack })
  }, [layout, windows, stack])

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
    <Transfers value={transfer}>
      <Language value={language}>
        <main className={styles.desktop} data-phone={phone || undefined} onDragOver={event => event.preventDefault()} onDrop={event => {
          if (event.defaultPrevented) return
          event.preventDefault()
          setNotice('externalDrop')
        }}>
          <div ref={workspace} className={styles.workspace}>
            {phone ? (switching || !focusedId) && (
              <Apps account={account} apps={apps} windows={windows} focusedId={focusedId}
                launch={app => { open(app); resume() }}
                activate={id => { dispatch({ type: 'activate', id }); resume() }} setLanguage={setLanguage} />
            ) : <div className={styles.shortcuts} role="group" aria-label={strings.shortcuts}>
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
            </div>}
            <PhoneView value={phone}>
              {windows.map(instance => (
                <WindowFrame key={instance.id} instance={instance} area={area} showApps={phone ? showApps : undefined}
                  layer={stack.indexOf(instance.id) + 1} focused={!switching && focusedId === instance.id} dispatch={dispatch} />
              ))}
            </PhoneView>
            {simulateDenied && <div className={styles.demo}><ErrorNotice kind="accessDenied" simulated /></div>}
          </div>
          {!phone && <Taskbar account={account} apps={apps} windows={windows} focusedId={focusedId} launch={launch}
            activate={id => dispatch({ type: 'activate', id })} setLanguage={setLanguage} />}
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
  )
}
