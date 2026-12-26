import { useContext, useState } from 'react'
import { createMessages, Language } from '../../../i18n'
import { problem, type Command, type Package } from '../api'
import { messages } from '../messages'
import common from '../Window.module.css'
import english from './locales/en.json'
import type { Choice, VersionView } from './model'
import styles from './Versions.module.css'

const dictionary = createMessages(english, import.meta.glob('./locales/*.json', { eager: true, import: 'default' }))
type Run = (command?: Command) => void

function useStrings() {
  const language = useContext(Language)
  return { language, t: dictionary.get(language), store: messages.get(language) }
}

function label(item: Package) {
  return `${item.version} · r${item.revision}`
}

function Access({ item }: { item: Package }) {
  const { store } = useStrings()
  return item.access.length
    ? <strong>{store.read} · <code>{item.access[0].destination}</code></strong>
    : <span>{store.none}</span>
}

function Summary({ data }: { data: VersionView['data'] }) {
  const { t } = useStrings()
  return <p>{t.state.replace('{count}', String(data.count)).replace('{interval}', String(data.interval))
    .replace('{schema}', String(data.schema))}</p>
}

function Details({ state, item }: { state: VersionView, item: Package }) {
  const { t, store } = useStrings()
  return <details>
    <summary>{t.details}</summary>
    <dl>
      <dt>{store.package}</dt><dd>runmybox / {item.id}<br /><code>{item.digest}</code></dd>
      <dt>{store.image}</dt><dd><code>{item.image}</code></dd>
      <dt>{store.instance}</dt><dd><code>{state.id}</code></dd>
      <dt>{store.identity}</dt><dd>{item.identity}</dd>
      {item === state.current && <>
        <dt>SHA-256</dt><dd><code>{state.data.hash}</code></dd>
        {state.point && <><dt>{t.point}</dt><dd><code>{state.point.data.hash}</code></dd></>}
      </>}
    </dl>
  </details>
}

function Point({ point }: { point: NonNullable<VersionView['point']> }) {
  const { language, t } = useStrings()
  return <div className={styles.point}>
    <strong>{t.point}</strong> · <time dateTime={point.at}>{new Date(point.at).toLocaleString(language)}</time>
    <Summary data={point.data} />
  </div>
}

function Review({ state, review, run }: {
  state: VersionView, review: NonNullable<VersionView['review']>, run: Run
}) {
  const { t, store } = useStrings()
  const [accepted, setAccepted] = useState(false)
  const { target, token } = review
  const { action } = target
  const restore = action === 'restore'
  const effect = restore ? t.restoreEffect : action === 'rollback' ? t.rollbackHint :
    action === 'grantUpgrade' ? t.grantEffect : target.schema === 2 ? t.migrateEffect :
    target.revision === '4' ? t.interruptEffect : t.switch

  return <>
    <p>{store.reviewed} · linux/arm64 · {store.isolated}</p>
    <div className={styles.compare}>
      {[state.current, target].map((item, index) =>
        <article className={styles.card} key={item.digest}>
          <span>{index ? t.target : t.current}</span>
          <h3>{label(item)}</h3>
          <Summary data={index ? (restore && state.point ? state.point.data : { ...state.data, schema: target.schema }) : state.data} />
          <Access item={item} />
          <code>sha256:{item.digest.slice(7, 23)}…</code>
          <Details state={state} item={item} />
        </article>)}
    </div>
    {restore && state.point && <Point point={state.point} />}
    <p className={common.notice}>{effect}{state.current.access.length > 0 && <> {t.withdrawEffect}</>}</p>
    {restore && <label className={styles.confirm}>
      <input type="checkbox" checked={accepted} onChange={event => setAccepted(event.target.checked)} />
      <span>{t.ack}</span>
    </label>}
    <div className={common.actions}>
      <button onClick={() => run({ action: 'cancel', token })}>{store.cancel}</button>
      <button className={common.primary} disabled={restore && (!accepted || !state.point)}
        onClick={() => run({ action, token })}>{t[action]}</button>
    </div>
  </>
}

function Option({ item, run }: { item: Choice, run: Run }) {
  const { store, t } = useStrings()
  const hint = item.action === 'rollback' ? t.rollbackHint : item.action === 'restore' ? t.restoreHint :
    item.schema === 2 ? t.migration : item.access.length ? t.reader : item.revision === '4' ? t.interrupted : t.compatible
  const action = item.action === 'rollback' ? t.reviewRollback : item.action === 'restore' ? t.reviewRestore : t.review
  return <article className={styles.option} aria-label={label(item)}>
    <div>
      <h3>{label(item)}</h3>
      <p>{hint}</p>
      {item.block && <strong className={common.issue}>{store[problem(item.block)]}</strong>}
    </div>
    {!item.block && <button onClick={() => run({ action: 'change', offer: item.key })}>{action}</button>}
  </article>
}

export function Versions({ state, stale, run }: { state: VersionView, stale: boolean, run: Run }) {
  const { store, t } = useStrings()
  const { current, healthy, outcome, review } = state
  const status = outcome === 'restore' ? t.restored : outcome === 'rollback' ? t.rolledBack : t.updated
  return <>
    <div className={common.toolbar}>
      <h2>{current.name} · {t.versions}</h2>
      {!review && <button className={common.refresh} onClick={() => run()}>{store.refresh}</button>}
    </div>
    <section>
      {stale && <p role="alert" className={common.notice}>{store.expired}</p>}
      {review ? <Review key={review.token} state={state} review={review} run={run} /> : <>
        <article className={styles.current}>
          <div className={common.heading}>
            <h3>{t.current} · {label(current)}</h3>
            {healthy && <strong className={common.active}>{t.healthy}</strong>}
          </div>
          {healthy && <Summary data={state.data} />}
          {outcome !== 'pending' && <Access item={current} />}
          <Details state={state} item={current} />
          {state.canWithdraw && <div className={common.actions}>
            <button onClick={() => run({ action: 'withdraw', package: state.id })}>{store.withdraw}</button>
          </div>}
        </article>
        {outcome === 'withdrawn' ? <p role="status">{t.withdrawn}</p> :
          outcome === 'pending' ? <p role="alert" className={common.notice}>{store.pending}</p> :
          !healthy ? <p role="alert" className={common.notice}>{t.unverified}</p> :
          outcome === 'blocked' || outcome === 'unchanged' ? <p role="alert" className={common.notice}>{t[outcome]}</p> :
          outcome && <p className={styles.success} role="status">{status}</p>}
        {state.point && <Point point={state.point} />}
        {state.choices.map(item => <Option key={item.key} item={item} run={run} />)}
      </>}
    </section>
  </>
}
