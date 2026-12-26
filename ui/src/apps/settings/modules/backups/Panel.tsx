import { useContext, useEffect, useRef, useState } from 'react'
import { SessionToken } from '../../../../desktop/SessionToken'
import { Language } from '../../../../i18n'
import { Glyph, Layout, type Navigation } from '../../Layout'
import { messages } from './messages'
import { Recovery, stamp, type Store, type Update, type View, Warnings } from './Recovery'
import styles from './Panel.module.css'

type Page = 'versions' | 'targets' | 'restore'
type Failure = 'disabled' | 'denied' | 'invalid' | 'changed' | 'unavailable' | 'failedRestore'

function Settings({ store, update, open, source, saved }: {
  store: Store, update: Update, open: () => void, source: boolean, saved: boolean,
}) {
  const t = messages.get(useContext(Language))
  const { id, policy, plan, online, points, app } = store
  const [automatic, setAutomatic] = useState(!!plan?.every)
  const [edited, setEdited] = useState(false)
  const title = app?.name ?? (plan ? t.target.replace('{id}', id) : id)
  const status = app && !app.granted ? t.noAccess : online ? t.online : app ? t.stopped : t.offline
  const count = points.length === 1 ? (plan ? t.oneCopy : t.onePoint) :
    (plan ? t.copies : t.points).replace('{count}', String(points.length))

  return <form className={styles.card} data-app={!!app} aria-label={title} onChange={() => setEdited(true)} onSubmit={event => {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    const every = Number(data.get('every'))
    if (policy) update('policy', { store: id, policy: { every, hours: Number(data.get('hours')), days: Number(data.get('days')) } })
    else update('plan', { store: id, plan: { every: automatic ? every : 0, keep: Number(data.get('keep')) } })
    setEdited(false)
  }}>
    <header className={styles.row}>
      <h3><Glyph path={plan ? 'M3 13l3-9h12l3 9M3 13h18v7H3zM6 16.5h1m3 0h1' :
        'M3 5h7l2 2h9v12H3zM3 10h18'} />{title}</h3>
      {plan ? <span className={online ? styles.good : styles.risk}>{status}</span> :
        <button className={styles.link} type="button" onClick={open} disabled={!points.length}>
          {online ? count : t.offline}
        </button>}
    </header>
    {app ? <div className={styles.row}>
      <small>{t.appSource} · {t.encrypted} · {app.scope}</small>
      <button type="button" className={styles.link} onClick={() =>
        update(app.granted ? 'review-revoke' : 'review-grant', { store: id })}>
        {app.granted ? t.revoke : t.review}
      </button>
    </div> : plan && <small>{t.builtIn}</small>}
    {(!app || app.granted) && <>
      {plan && <label className={styles.check}>
        <input type="checkbox" checked={automatic} onChange={event => setAutomatic(event.target.checked)} />{t.automatic}
      </label>}
      <div className={styles.fields}>
        <label>{t.every}<input name="every" type="number" disabled={!!plan && !automatic}
          required min={1} max={plan ? 168 : 24} defaultValue={policy?.every ?? (plan?.every || 24)} /></label>
        {policy && <>
          <label>{t.recent}<input name="hours" type="number" required min={1} max={72} defaultValue={policy.hours} /></label>
          <label>{t.daily}<input name="days" type="number" required min={1} max={60} defaultValue={policy.days} /></label>
        </>}
        {plan && <label>{t.keep}<input name="keep" type="number" required min={1} max={20} defaultValue={plan.keep} /></label>}
        <button type="submit" className={styles.primary} disabled={!edited}>{saved && !edited ? t.saved : t.save}</button>
      </div>
      {plan && <>
        <div className={styles.row}>
          {online && <button type="button" className={styles.link} onClick={open} disabled={!points.length}>{count}</button>}
          {store.next && <small>{t.next} · {stamp(store.next)}</small>}
        </div>
        <div className={styles.row}>
          {app ? <>
            <button type="button" onClick={() => update(online ? 'stop' : 'start', { store: id })}>
              {online ? t.stop : t.start}
            </button>
            {app.uploading ? <span role="status">{t.paused}</span> :
              <button type="button" disabled={!online || !source || edited}
                onClick={() => update('pause-upload', { store: id })}>{t.pause}</button>}
          </> : <button type="button" onClick={() => update(online ? 'detach' : 'attach', { store: id })}>
            {online ? t.detach : t.attach}
          </button>}
          {app?.uploading ? <button type="button" className={styles.primary}
            onClick={() => update('finish-upload', { store: id })}>{t.finish}</button> :
            <button type="button" className={styles.primary} disabled={!online || !source || edited}
              onClick={() => update('backup', { store: id })}>{t.backup}</button>}
        </div>
      </>}
    </>}
    <Warnings store={store} />
  </form>
}

function Access({ view, update }: { view: View, update: Update }) {
  const t = messages.get(useContext(Language))
  const store = view.stores.find(s => s.app)
  const [accepted, setAccepted] = useState(false)
  if (!store?.app || !view.access) return null
  const { name, scope, revision } = store.app
  const { token, grant } = view.access
  return <div className={styles.card}>
    <h3>{name} · {t.appSource}</h3>
    <p>{(grant ? t.grantInfo : t.revokeInfo).replace('{scope}', scope)}</p>
    <p>{grant ? t.restrictions : t.retained}</p>
    <div className={styles.file}><small>SHA-256</small><code>{revision}</code></div>
    <label className={styles.check}>
      <input type="checkbox" checked={accepted} onChange={event => setAccepted(event.target.checked)} />
      {grant ? t.allow : t.withdraw}
    </label>
    <div className={styles.actions}>
      <button onClick={() => update('cancel-access', { store: store.id, token })}>{t.cancel}</button>
      <button className={grant ? styles.primary : styles.replace} disabled={!accepted}
        onClick={() => update('confirm-access', { store: store.id, token, acknowledge: true })}>
        {grant ? t.grant : t.revoke}
      </button>
    </div>
  </div>
}

export default function Panel(navigation: Navigation) {
  const t = messages.get(useContext(Language))
  const token = useContext(SessionToken)
  const [view, setView] = useState<View>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Failure>()
  const [page, setPage] = useState<Page>('versions')
  const [selected, setSelected] = useState('')
  const [saved, setSaved] = useState('')
  const operation = useRef<AbortController | null>(null)
  const panel = useRef<HTMLElement>(null)

  async function update(action = '', data: { store?: string } = {}) {
    if (!token || operation.current) return
    const controller = new AbortController()
    operation.current = controller
    setBusy(true)
    setError(undefined)
    setSaved('')
    try {
      const result = await fetch('/api/v1/backups' + (action ? '/' + action : ''), {
        method: action ? 'POST' : 'GET', cache: 'no-store',
        headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]),
        body: action ? JSON.stringify(data) : undefined,
      })
      if (result.status === 401) location.replace('/login?expired')
      const body = await result.json()
      if (controller.signal.aborted) return
      if (!result.ok) {
        setError(result.status === 403 ? 'denied' : result.status === 409 ? 'changed' :
          result.status === 400 ? 'invalid' : body.code === 'BACKUPS_DISABLED' ? 'disabled' :
            body.code === 'RESTORE_FAILED' ? 'failedRestore' : 'unavailable')
        setView(undefined)
      } else {
        setView(body)
        if (action === 'policy' || action === 'plan') setSaved(data.store ?? '')
        if (body.restored || body.confirmation || body.access) panel.current?.scrollTo(0, 0)
        if (action.endsWith('-access')) requestAnimationFrame(() =>
          panel.current?.querySelector('[data-app="true"]')?.scrollIntoView({ block: 'nearest' }))
      }
    } catch {
      if (!controller.signal.aborted) {
        setError('unavailable')
        setView(undefined)
      }
    } finally {
      if (!controller.signal.aborted) {
        operation.current = null
        setBusy(false)
      }
    }
  }

  useEffect(() => {
    setView(undefined)
    void update()
    return () => {
      operation.current?.abort()
      operation.current = null
    }
  }, [token])

  function go(next: Page, id = '') {
    setPage(next)
    setSelected(id)
    setSaved('')
    if (view?.restored) setView({ ...view, restored: undefined })
    panel.current?.scrollTo(0, 0)
  }

  const locked = busy || !!view?.confirmation || !!view?.access
  return <Layout {...navigation} links={[]} overview={() => go('versions')} locked={locked}>
    <section className={styles.panel} ref={panel}>
      <header className={styles.row}>
        <h2>{t.title}{view && <small>{t.test}</small>}</h2>
        {token && <button disabled={locked} onClick={() => update()}>{t.refresh}</button>}
      </header>
      {!token ? <p>{t.disabled}</p> : error ? <p role="alert">{t[error]}</p> :
        !view ? <p role="status">{t.loading}</p> : <fieldset disabled={busy}>
          <div className={styles.pages}>
            {(['versions', 'targets', 'restore'] as const).map(key =>
              <button key={key} aria-pressed={page === key} disabled={locked}
                onClick={() => go(key)}>{t[key]}</button>)}
          </div>
          {!view.confirmation && !view.restored && !view.access && <div className={styles.tools}>
            <small>{stamp(view.hour)}{!view.source && <b> · {t.withheld}</b>}</small>
            {page === 'versions' && <button disabled={!view.source} onClick={() => update('edit')}>{t.edit} · {view.revision + 1}</button>}
            {page !== 'versions' && <button onClick={() => update(view.source ? 'detach' : 'attach', { store: 'source' })}>
              {view.source ? t.withhold : t.returnSource}</button>}
            <button onClick={() => update('advance')}>{t.advance}</button>
          </div>}
          {view.access ? <Access view={view} update={update} /> :
            page === 'restore' ? <Recovery view={view} selected={selected} update={update} reset={() => go('restore', view.restored?.store)} /> :
            <>
              <div className={page === 'targets' ? styles.targets : undefined}>
                {view.stores.filter(s => page === 'targets' ? s.plan : s.policy).map(s =>
                  <Settings key={s.id + JSON.stringify(s.policy ?? s.plan)} store={s} source={view.source}
                    saved={saved === s.id} update={update} open={() => go('restore', s.id)} />)}
              </div>
              <p>{page === 'targets' ? t.shared : t.local}</p>
            </>}
        </fieldset>}
    </section>
  </Layout>
}
