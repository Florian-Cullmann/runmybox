import { useContext, useEffect, useRef, useState } from 'react'
import { SessionToken } from '../../../../desktop/SessionToken'
import { Language } from '../../../../i18n'
import { expires, messages, sharingChanged, type Scope } from '../../../../sharing/messages'
import { Layout, type Navigation } from '../../Layout'
import styles from './Panel.module.css'

interface Policy {
  enabled: boolean
  version: number
  links: (Scope & { id: string })[]
}

export default function Sharing(navigation: Navigation) {
  const language = useContext(Language)
  const t = messages.get(language)
  const token = useContext(SessionToken)
  const [policy, setPolicy] = useState<Policy>()
  const [error, setError] = useState<'denied' | 'failed'>()
  const [busy, setBusy] = useState(false)
  const operation = useRef<AbortController | null>(null)

  async function update(path = '', input?: object) {
    if (!token || operation.current) return
    const controller = new AbortController()
    operation.current = controller
    setBusy(true)
    setError(undefined)
    try {
      const result = await fetch('/api/v1/links' + path, {
        method: input ? 'POST' : 'GET', cache: 'no-store',
        headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]),
        body: input && JSON.stringify(input),
      })
      if (result.status === 401) location.replace('/login?expired')
      if (result.status === 403) {
        setPolicy(undefined)
        setError('denied')
      } else {
        if (!result.ok) throw new Error()
        setPolicy(await result.json())
        if (input) window.dispatchEvent(new Event(sharingChanged))
      }
    } catch {
      if (!controller.signal.aborted) {
        setPolicy(undefined)
        setError('failed')
      }
    } finally {
      if (!controller.signal.aborted) {
        operation.current = null
        setBusy(false)
      }
    }
  }

  function refresh() { void update() }
  useEffect(() => {
    refresh()
    window.addEventListener(sharingChanged, refresh)
    window.addEventListener('focus', refresh)
    return () => {
      operation.current?.abort()
      operation.current = null
      window.removeEventListener(sharingChanged, refresh)
      window.removeEventListener('focus', refresh)
    }
  }, [token])

  useEffect(() => {
    if (!policy?.links.length) return
    const next = Math.min(...policy.links.map(link => Date.parse(link.expiresAt))) - Date.now()
    if (next <= 0) return
    const timer = window.setTimeout(refresh, next + 500)
    return () => window.clearTimeout(timer)
  }, [policy])

  return <Layout {...navigation} links={[]} overview={refresh} locked={busy}>
    <section className={styles.panel} aria-busy={busy}>
      <header><h2>{t.title}</h2><button disabled={busy} onClick={refresh}>{t.refresh}</button></header>
      {error && <p role="alert">{t[error]}</p>}
      {policy && <>
        <div className={styles.card}>
          <div className={styles.row}>
            <strong>{t.policy} <span data-enabled={policy.enabled}>{policy.enabled ? t.on : t.off}</span></strong>
            <button disabled={busy} onClick={() => void update('/policy', { enabled: !policy.enabled, version: policy.version })}>
              {policy.enabled ? t.disable : t.enable}
            </button>
          </div>
          <p>{t.local}</p>
        </div>
        {policy.enabled && <>
          <h3>{t.active}</h3>
          {policy.links.length === 0 ? <p>{t.none} {t.manage}</p> : <ul className={styles.card}>
            {policy.links.map(link => <li className={styles.row} key={link.id}>
              <div><strong>{link.path}</strong><p>{t[link.mode]} · {expires(language, link.expiresAt)}</p></div>
              <button disabled={busy} onClick={() => void update('/revoke', { id: link.id })}>{t.revoke}</button>
            </li>)}
          </ul>}
        </>}
      </>}
    </section>
  </Layout>
}
