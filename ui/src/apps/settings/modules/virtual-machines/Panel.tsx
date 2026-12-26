import { useContext, useEffect, useRef, useState } from 'react'
import { SessionToken } from '../../../../desktop/SessionToken'
import { Language } from '../../../../i18n'
import { Layout, type Navigation } from '../../Layout'
import { messages } from './messages'
import styles from './Panel.module.css'

type Network = 'off' | 'isolated'
const states = ['empty', 'creating', 'stopped', 'starting', 'running', 'stopping', 'failed'] as const
type View = {
  kvm: string
  id?: string
  network?: Network
  state: typeof states[number]
  digest?: string
  retained?: boolean
}

function checked(v: View): View {
  if (!states.includes(v.state) ||
    (v.state !== 'empty' && (!v.id || !/^[A-Z2-7]{26,128}$/.test(v.id) ||
      (v.network !== 'off' && v.network !== 'isolated'))) ||
    (v.digest !== undefined && !/^[0-9a-f]{64}$/.test(v.digest))) throw new Error()
  return { kvm: v.kvm, id: v.id, state: v.state, network: v.network, digest: v.digest, retained: v.retained === true }
}

export default function Panel(navigation: Navigation) {
  const language = useContext(Language)
  const t = messages.get(language)
  const token = useContext(SessionToken)
  const [view, setView] = useState<View>()
  const [network, setNetwork] = useState<Network>('off')
  const [failure, setFailure] = useState<'disabled' | 'denied' | 'unavailable'>()
  const [busy, setBusy] = useState(false)
  const request = useRef<AbortController | null>(null)

  async function send(action?: 'create' | 'start' | 'stop') {
    if (!token || request.current) return
    const abort = new AbortController()
    request.current = abort
    setBusy(true)
    try {
      const body = action === 'create' ? { action, network } : { action, id: view?.id }
      const res = await fetch('/api/v1/vm', {
        headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
        method: action ? 'POST' : 'GET', cache: 'no-store',
        body: action ? JSON.stringify(body) : undefined,
        signal: AbortSignal.any([abort.signal, AbortSignal.timeout(12000)]),
      })
      if (abort.signal.aborted) return
      if (res.status === 401) return location.replace('/login?expired')
      if (!res.ok) {
        setFailure(res.status === 404 ? 'disabled' : res.status === 403 ? 'denied' : 'unavailable')
        setView(undefined)
        return
      }
      const result = checked(await res.json())
      if (!abort.signal.aborted) {
        setView(result)
        setFailure(undefined)
      }
    } catch {
      if (!abort.signal.aborted) {
        setView(undefined)
        setFailure('unavailable')
      }
    } finally {
      if (request.current === abort) {
        request.current = null
        setBusy(false)
      }
    }
  }

  useEffect(() => {
    setView(undefined)
    setNetwork('off')
    void send()
    return () => { request.current?.abort(); request.current = null }
  }, [token])
  const state = view?.state
  useEffect(() => {
    if (!view || busy || state === 'empty' || state === 'failed') return
    const timer = setTimeout(() => void send(), state === 'running' || state === 'stopped' ? 5000 : 650)
    return () => clearTimeout(timer)
  }, [view, busy, token])

  const issue = token ? failure : 'disabled'
  return <Layout {...navigation} links={[]} overview={() => void send()} locked={false}>
    <section className={styles.panel}>
      <header><h2>{t.title}</h2>
        {token && <button disabled={busy} onClick={() => void send()}>{t.refresh}</button>}
      </header>
      {issue && <p role="alert">{t[issue]}</p>}
      {!issue && !view && <p role="status">{t.loading}</p>}
      {!issue && view && <article>
        <header><h3>Debian ARM64</h3><span data-state={state} role="status">{t[view.state]}</span></header>
        <p>{t.test}{view.kvm === 'KVM_UNAVAILABLE' && ' · ' + t.kvm}</p>
        <dl>
          <dt>{t.disk}</dt><dd>32 MiB · ext4</dd>
          <dt>{t.owner}</dt><dd>{t.creator}</dd>
          <dt>{t.network}</dt>
          <dd>{state === 'empty' ?
            <select aria-label={t.network} value={network} disabled={busy}
              onChange={event => setNetwork(event.target.value === 'isolated' ? 'isolated' : 'off')}>
              <option value="off">{t.off}</option>
              <option value="isolated">{t.isolated}</option>
            </select> : t[view.network ?? 'off']}</dd>
        </dl>
        <p>{t.none}</p>
        {state === 'failed' && <p role="alert">{t.recovery}</p>}
        {view.digest && <details>
          <summary>{view.retained ? t.retained : t.written}</summary>
          <code>SHA-256 · {view.digest}</code>
        </details>}
        {state === 'empty' && <button disabled={busy} onClick={() => void send('create')}>{t.create}</button>}
        {state === 'stopped' && <button disabled={busy} onClick={() => void send('start')}>{t.start}</button>}
        {state === 'running' && <button disabled={busy} onClick={() => void send('stop')}>{t.stop}</button>}
      </article>}
    </section>
  </Layout>
}
