import { useContext, useEffect, useRef, useState } from 'react'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import { WebLaunch } from './Web'
import { problem, request, type Command, type Failure, type Installation, type Offer, type Review, type View } from './api'
import { messages } from './messages'
import { Versions } from './versions/Versions'
import styles from './Window.module.css'

function useStrings() {
  return messages.get(useContext(Language))
}

type Run = (command?: Command) => void

function Icon({ id }: { id: string }) {
  const designs = {
    clock: ['#107a82', 'M36 24a12 12 0 1 1-24 0 12 12 0 1 1 24 0M24 17v8l5 3'],
    reader: ['#3865c1', 'M12 12h8q4 0 4 4 0-4 4-4h8v21h-8q-4 0-4 3 0-3-4-3h-8ZM24 16v19'],
    report: ['#7859b8', 'M13 11v24h23M20 28v-6m7 6V12m7 16V17'],
    timer: ['#b26225', 'M35 26a11 11 0 1 1-22 0 11 11 0 1 1 22 0M24 15v-5m-4 0h8M24 26l5-5m3-3 3-3'],
  }
  const [fill, path] = Object.hasOwn(designs, id) ? designs[id as keyof typeof designs] : ['#526d8e', 'M13 13h22v22H13Z']
  return <svg width="48" height="48" viewBox="0 0 48 48" aria-hidden="true">
    <rect width="48" height="48" rx="12" fill={fill} />
    <path d={path} fill="none" stroke="white" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" />
  </svg>
}

function Title({ item }: { item: Offer | Installation }) {
  return <div className={styles.title}>
    <h3>{item.name}</h3>
    <span>{item.version} · r{item.revision}</span>
  </div>
}

function Access({ item }: { item: Offer | Installation }) {
  const t = useStrings()
  return <>{item.access.map(a =>
    <span key={a.destination}>{a.folder} → <code>{a.destination}</code> · {a.mode === 'read-only' ? t.read : t.write}</span>)}</>
}

function Details({ item }: { item: Offer | Installation }) {
  const t = useStrings()
  return <details>
    <summary>{t.details}</summary>
    <dl>
      <dt>{t.package}</dt><dd>runmybox / {item.id}<br /><code>{item.digest}</code></dd>
      {item.image && <><dt>{t.image}</dt><dd><code>{item.image}</code></dd></>}
      <dt>{t.identity}</dt><dd>{item.identity}</dd>
      {item.access.map(a => <div key={a.destination} className={styles.purpose}>
        <dt>{a.folder}</dt><dd>{a.purpose}</dd>
      </div>)}
      {'instance' in item && <>
        <dt>{t.owner}</dt><dd>{item.instance.owner}</dd>
        <dt>{t.instance}</dt><dd><code>{item.instance.id}</code></dd>
        <dt>{t.local}</dt><dd><code>{item.instance.definition.services.app.image}</code></dd>
      </>}
    </dl>
  </details>
}

function Candidate({ item, run }: { item: Offer, run: Run }) {
  const t = useStrings()
  const [interval, setIntervalValue] = useState('')
  const required = item.interval === 'required'
  const needsAccess = item.access.length > 0
  const installed = item.block === 'ALREADY_INSTALLED'
  return <article className={styles.item} aria-label={item.name}>
    <Icon id={item.id} />
    <div className={styles.description}>
      <Title item={item} />
      {needsAccess ? <p>{t.requested} · <Access item={item} /></p> :
        <p>{t.none}{item.port ? ' · 127.0.0.1:' + item.port + ' TCP' : ''}</p>}
      {item.accessChanged && <strong className={styles.issue}>{t.changedAccess}</strong>}
      {item.block && !installed && <p className={styles.issue}>{t[problem(item.block)]}</p>}
      {!item.block && required && <label>{t.interval}
        <select value={interval} onChange={event => setIntervalValue(event.target.value)}>
          <option value="">{t.select}</option>
          {['1', '5', '10'].map(value => <option value={value} key={value}>{value} s</option>)}
        </select>
      </label>}
      {!required && item.interval && <span className={styles.interval}>{t.interval} · {item.interval} s</span>}
      <Details item={item} />
    </div>
    {installed && <strong className={styles.active}>{t.already}</strong>}
    {!item.block && <button className={needsAccess ? undefined : styles.primary} disabled={required && !interval}
      onClick={() => run({ action: needsAccess ? 'review' : 'install', package: item.id, offer: item.key,
        interval: required ? interval : undefined })}>{needsAccess ? t.review : t.install}</button>}
  </article>
}

function Service({ item, admin, run }: { item: Installation, admin: boolean, run: Run }) {
  const t = useStrings()
  const { instance } = item
  return <article className={styles.item} aria-label={item.name}>
    <Icon id={item.id} />
    <div className={styles.description}>
      <Title item={item} />
      <p>{instance.folder ? <Access item={item} /> : t.none} · {t.isolated}</p>
      {item.revoked && <p className={styles.issue}>{t.revoked}</p>}
      {item.web && !item.revoked && instance.state === 'running' && <WebLaunch item={item} />}
      <span className={styles.interval}>{t.interval} · {item.interval} s</span>
      <Details item={item} />
      {admin && (instance.folder || instance.state === 'revoking') &&
        <button onClick={() => run({ action: 'withdraw', package: instance.id })}>{t.withdraw}</button>}
    </div>
    <strong className={instance.state === 'running' ? styles.active : undefined}>{t[instance.state]}</strong>
  </article>
}

function Decision({ review, run }: { review: Review, run: Run }) {
  const t = useStrings()
  const { token, installation: item, withdraw } = review
  return <section className={styles.review}>
    <h2>{withdraw ? t.withdraw : t.review}</h2>
    <Title item={item} />
    <p>{t.reviewed} · linux/arm64{item.interval && <> · {t.interval} {item.interval} s</>}</p>
    <dl>
      <dt>{t.before}</dt><dd>{withdraw ? <Access item={item} /> : t.none}</dd>
      <dt>{t.after}</dt><dd>{withdraw ? t.none : <Access item={item} />}</dd>
      <dt>{t.identity}</dt><dd>{item.identity}</dd>
      <dt>{t.instance}</dt><dd><code>{item.instance.id}</code></dd>
    </dl>
    <p className={styles.notice}>{withdraw ? t.stopEffect : t.grantEffect}</p>
    <Details item={item} />
    <div className={styles.actions}>
      <button onClick={() => run({ action: 'cancel', token })}>{t.cancel}</button>
      <button className={styles.primary} onClick={() => run({ action: 'confirm', token })}>
        {withdraw ? t.withdraw : t.grant}
      </button>
    </div>
  </section>
}

export default function Store() {
  const t = useStrings()
  const token = useContext(SessionToken)
  const [view, setView] = useState<View>()
  const [review, setReview] = useState<Review>()
  const [installed, select] = useState(false)
  const [error, setError] = useState<Failure>()
  const [busy, setBusy] = useState(true)
  const pending = useRef<AbortController | null>(null)
  const content = useRef<HTMLDivElement>(null)

  async function run(command?: Command) {
    pending.current?.abort()
    const controller = new AbortController()
    pending.current = controller
    setBusy(true)
    setError(undefined)
    const result = await request(token ?? '', command, controller.signal)
    if (controller.signal.aborted) return
    setBusy(false)
    setError(result.error)
    setReview(result.review)
    if (result.view) {
      setView(result.view)
      if (command?.action === 'install' || command?.action === 'confirm' || !result.view.installer) select(true)
    } else if (result.error) {
      setView(undefined)
    }
    if (content.current) content.current.scrollTop = 0
  }

  useEffect(() => {
    setView(undefined)
    setReview(undefined)
    select(false)
    void run()
    return () => pending.current?.abort()
  }, [token])

  return <div className={styles.window} ref={content} aria-busy={busy}>
    <fieldset disabled={busy}>
      {review ? <Decision review={review} run={run} /> : view?.versions ?
        <Versions state={view.versions} stale={view.stale} run={run} /> : <>
        <div className={styles.toolbar}>
          {view?.installer && <>
            <button aria-pressed={!installed} onClick={() => select(false)}>{t.catalog}</button>
            <button aria-pressed={installed} onClick={() => select(true)}>{t.installed} ({view.installed.length})</button>
          </>}
          <button className={styles.refresh} onClick={() => run()}>{t.refresh}</button>
        </div>
        <section>
          {error && <p role="alert" className={styles.notice}>{t[error]}</p>}
          {busy && !view && <p role="status">{t.loading}</p>}
          {view && <>
            {!view.installer && <p className={styles.notice}>{t.denied}</p>}
            {view.unavailable && <p role="alert" className={styles.notice}>{t.noCatalog}</p>}
            {view.stale && <p role="alert" className={styles.notice}>{t.expired}</p>}
            {view.installer && !view.unavailable && <div className={styles.heading}>
              <h2>{t.reviewed}</h2><span>linux/arm64</span>
            </div>}
            {installed ? <>
              {!view.installed.length && <p>{t.empty}</p>}
              {view.installed.map(item => <Service key={item.instance.id} item={item} admin={view.admin} run={run} />)}
            </> : view.offers.map(item => <Candidate key={item.key} item={item} run={run} />)}
          </>}
        </section>
      </>}
    </fieldset>
  </div>
}
