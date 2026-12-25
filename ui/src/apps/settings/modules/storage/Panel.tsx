import { useContext, useEffect, useRef, useState } from 'react'
import { SessionToken } from '../../../../desktop/SessionToken'
import { Language } from '../../../../i18n'
import { Glyph, Layout, type Navigation } from '../../Layout'
import { messages } from './messages'
import styles from './Panel.module.css'

interface Drive {
  id: string
  bytes: number
  role: 'member' | 'candidate' | 'small'
}

interface View {
  phase: 'ready' | 'adding' | 'reshaping' | 'resizing' | 'checking' | 'done' | 'failed'
  health: 'healthy' | 'busy' | 'reduced' | 'unknown'
  drives: Drive[]
  capacity: number
  available: number
  projected: number
  component: number
  offset: number
  payload: number
  progress?: number
  durationMs?: number
  verified?: number
}

type Approval = { target: string, token: string }
type Failure = 'disabled' | 'denied' | 'changed' | 'unavailable'

export default function Panel(navigation: Navigation) {
  const language = useContext(Language)
  const t = messages.get(language)
  const token = useContext(SessionToken)
  const [view, setView] = useState<View>()
  const [approval, setApproval] = useState<Approval>()
  const [accepted, setAccepted] = useState(false)
  const [error, setError] = useState<Failure>()
  const [busy, setBusy] = useState(false)
  const operation = useRef<AbortController | null>(null)
  const phase = view?.phase
  const running = phase && phase !== 'ready' && phase !== 'done' && phase !== 'failed' ? phase : undefined

  async function update(action = '', input?: { target: string, token?: string, acknowledge?: boolean }) {
    if (!token || operation.current) return
    const controller = new AbortController()
    operation.current = controller
    setBusy(true)
    setError(undefined)
    try {
      const result = await fetch('/api/v1/storage' + action, {
        method: input ? 'POST' : 'GET', cache: 'no-store',
        headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]),
        body: input && JSON.stringify(input),
      })
      if (result.status === 401) location.replace('/login?expired')
      const data = await result.json()
      if (controller.signal.aborted) return
      if (!result.ok) {
        setError(result.status === 403 ? 'denied' : result.status === 409 ? 'changed' :
          data.code === 'STORAGE_DISABLED' ? 'disabled' : 'unavailable')
        setView(undefined)
        setApproval(undefined)
      } else {
        setView(data.view)
        setApproval(action === '/review' && input && data.token ?
          { target: input.target, token: data.token } : undefined)
      }
    } catch {
      if (!controller.signal.aborted) {
        setView(undefined)
        setApproval(undefined)
        setError('unavailable')
      }
    } finally {
      if (!controller.signal.aborted) {
        operation.current = null
        setAccepted(false)
        setBusy(false)
      }
    }
  }

  function refresh() { void update() }
  useEffect(() => {
    setView(undefined)
    setApproval(undefined)
    refresh()
    return () => {
      operation.current?.abort()
      operation.current = null
    }
  }, [token])
  useEffect(() => {
    if (!running || busy) return
    const timer = window.setTimeout(refresh, 350)
    return () => window.clearTimeout(timer)
  }, [running, busy, view])

  const number = new Intl.NumberFormat(language, { maximumFractionDigits: 1 })
  const mib = (bytes: number) => number.format(bytes / 2 ** 20) + ' MiB'
  const members = view?.drives.filter(d => d.role === 'member') ?? []
  const target = view?.drives.find(d => d.id === approval?.target && d.role === 'candidate')
  const healthy = view?.health === 'healthy'

  return <Layout {...navigation} links={[]} overview={refresh} locked={!!approval || (busy && !running)}>
    <section className={styles.panel}>
      <header className={styles.row}>
        <h2>{t.title}</h2>
        {!approval && !running && token && <button disabled={busy} onClick={refresh}>{t.refresh}</button>}
      </header>
      {!token ? <p>{t.disabled}</p> : error ? <p role="alert">{t[error]}</p> :
        !view ? <p role="status">{t.loading}</p> : <>
          <div className={styles.card}>
            <div className={styles.row}>
              <strong>{t.pool} · {members.length} {t.drives}</strong>
              <span className={styles.health} data-health={view.health}>{t[view.health]}</span>
            </div>
            <div className={styles.meter}>
              <div style={{ width: (1 - view.available / view.capacity) * 100 + '%' }} />
            </div>
            <div className={styles.row}>
              <span>{mib(view.available)} {t.free}</span>
              <span>{mib(view.capacity)} {t.total}</span>
            </div>
          </div>
          {view.phase === 'ready' && !healthy && <p role="alert">{t.blocked}</p>}
          {view.phase === 'ready' && (approval && target ?
            <div className={styles.card}>
              <strong>{t.target} {target.id} · {mib(target.bytes)}</strong>
              <p>{t.after} <b>{mib(view.projected)}</b> · {t.gain} {mib(view.projected - view.capacity)}</p>
              <p>{t.redistribute.replace('{size}', mib(view.payload))}</p>
              <p className={styles.risk}>{t.risk}</p>
              <label><input type="checkbox" checked={accepted} disabled={busy || !healthy}
                onChange={event => setAccepted(event.target.checked)} />
                {t.confirm.replace('{drive}', target.id)}</label>
              <div className={styles.actions}>
                <button disabled={busy} onClick={() => update('/cancel', approval)}>{t.cancel}</button>
                <button className={styles.primary} disabled={busy || !accepted || !healthy}
                  onClick={() => update('/confirm', { ...approval, acknowledge: true })}>{t.add}</button>
              </div>
            </div> : <>
              <h3>{t.empty}</h3>
              <div className={styles.card}>
                {view.drives.filter(d => d.role !== 'member').map(d =>
                  <div key={d.id} className={styles.drive}>
                    <Glyph path="M3 13l3-9h12l3 9M3 13h18v7H3zM6 16.5h1m3 0h1" />
                    <strong>{d.id}</strong><span>{mib(d.bytes)}</span>
                    {d.role === 'small' ? <small>{t.small.replace('{size}', mib(view.component + view.offset))}</small> :
                      <button className={styles.primary} disabled={!healthy || busy || !!approval}
                        onClick={() => update('/review', { target: d.id })}>{t.review}</button>}
                  </div>)}
              </div>
            </>)}
          {running && <div className={styles.card} role="status">
            <strong>{t[running]} {view.progress != null && view.progress + '%'}</strong>
            <progress aria-label={t[running]} value={view.progress} max={100} />
            <p>{t.risk}</p>
          </div>}
          {view.phase === 'done' && <div className={styles.card} role="status">
            <strong>{t.done}</strong>
            <p>{t.verified.replace('{count}', String(view.verified)).replace('{time}', number.format((view.durationMs ?? 0) / 1000))}</p>
          </div>}
          {view.phase === 'failed' && <p role="alert">{t.failed}</p>}
          <details>
            <summary>{t.expert} · Linux MD RAID5 · ext4</summary>
            {members.map(d => <div key={d.id} className={styles.row}><span>{d.id}</span>{mib(d.bytes)}</div>)}
            <div className={styles.row}><span>{t.component}</span>{mib(view.component)}</div>
            <div className={styles.row}><span>{t.offset}</span>{number.format(view.offset / 1024)} KiB</div>
            <div className={styles.row}><span>{t.reserve}</span>
              {mib(members.reduce((n, d) => n + d.bytes - view.component - view.offset, 0))}</div>
            <div className={styles.row}><span>{t.recovery}</span>{t.unverified}</div>
            <p>{t.note}</p>
          </details>
        </>}
    </section>
  </Layout>
}
