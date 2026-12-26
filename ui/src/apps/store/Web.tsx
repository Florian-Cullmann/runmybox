import { useContext, useEffect, useState } from 'react'
import { OpenSibling, type WindowServices } from '../../desktop/app'
import { useDesktopPreferences } from '../../desktop/preferences'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import type { Installation } from './api'
import { messages } from './messages'
import styles from './Web.module.css'

interface WebInfo { name: string, embed: boolean }

// A frame's load event cannot tell us whether the app allowed embedding.
// Read its policy separately. Navigation rechecks access and the actual page.
function useWebInfo(id: string, refresh: Installation | boolean) {
  const token = useContext(SessionToken)
  const [info, setInfo] = useState<WebInfo | null>()
  useEffect(() => {
    const controller = new AbortController()
    async function check() {
      try {
        const response = await fetch('/api/v1/web-apps/' + encodeURIComponent(id), {
          headers: { 'X-CSRF-Token': token ?? '' },
          signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]),
        })
        const result = response.ok && await response.json()
        if (!controller.signal.aborted) {
          setInfo(typeof result.name === 'string' && typeof result.embed === 'boolean' ? result : null)
        }
      } catch {
        if (!controller.signal.aborted) setInfo(null)
      }
    }
    void check()
    return () => controller.abort()
  }, [id, token, refresh])
  return info
}

function NewTab({ id }: { id: string }) {
  const t = messages.get(useContext(Language))
  return <a className={styles.tab} href={'/web-apps/' + encodeURIComponent(id)}
    target="_blank" rel="noopener noreferrer">{t.newTab}
    <svg aria-hidden="true" width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor"
      strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
      <path d="M7 3H2v11h11V9M9 2h5v5M14 2 7 9" />
    </svg>
  </a>
}

export function WebLaunch({ item }: { item: Installation }) {
  const t = messages.get(useContext(Language))
  const open = useContext(OpenSibling)
  const { preferences, updatePreferences } = useDesktopPreferences()
  const id = item.instance.id
  // A refresh of the inventory also retries failed policy checks.
  const info = useWebInfo(id, item)
  const tabs = preferences.webTabs ?? []
  const tab = tabs.includes(item.id)
  if (info === undefined) return <p role="status">{t.checkingWeb}</p>
  if (!info) return <p role="alert">{t.webUnavailable}</p>
  return <div className={styles.actions}>
    {info.embed ? <label>{t.openIn}
      <select value={tab ? 'tab' : 'window'} onChange={event => {
        updatePreferences({ webTabs: event.target.value === 'tab' ? [...tabs, item.id] : tabs.filter(key => key !== item.id) })
      }}>
        <option value="window">{t.windowMode}</option>
        <option value="tab">{t.tabMode}</option>
      </select>
    </label> : <span>{t.tabOnly}</span>}
    {tab || !info.embed ? <NewTab id={id} /> :
      <button disabled={!open} onClick={() => open?.({ version: 1, data: id })}>{t.openWeb}</button>}
  </div>
}

export function WebWindow({ id, focused, services }: { id: string, focused: boolean, services: WindowServices }) {
  const t = messages.get(useContext(Language))
  const info = useWebInfo(id, focused)
  useEffect(() => {
    services.setTitle(info?.name ?? t.name)
  }, [info?.name, services, t.name])

  if (info === undefined) return <p role="status">{t.checkingWeb}</p>
  if (!info) return <p role="alert">{t.webUnavailable}</p>
  return <div className={styles.view}>
    <div className={styles.actions}>
      {!info.embed && <span>{t.tabOnly}</span>}
      <NewTab id={id} />
    </div>
    {info.embed && <iframe title={info.name} sandbox="" referrerPolicy="no-referrer"
      data-focused={focused} src={'/web-apps/' + encodeURIComponent(id)} />}
  </div>
}
