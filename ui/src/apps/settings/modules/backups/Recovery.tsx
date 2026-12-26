import { useContext, useState } from 'react'
import { Language } from '../../../../i18n'
import { messages } from './messages'
import styles from './Panel.module.css'

interface Point {
  id: string
  created: string
  items: string[]
}

export interface Store {
  id: string
  online: boolean
  failed: boolean
  next?: string
  policy?: { every: number, hours: number, days: number }
  plan?: { every: number, keep: number }
  app?: { name: string, revision: string, scope: string, granted: boolean, uploading: boolean, pruneFailed?: boolean }
  points: Point[]
  incomplete: number
  corrupt: number
}

type Destination = 'source' | 'recovered'

export interface View {
  hour: string
  source: boolean
  revision: number
  stores: Store[]
  access?: { token: string, grant: boolean }
  confirmation?: { token: string, store: string, item: string, destination: Destination, created: string, count: number }
  restored?: {
    destination: Destination
    store: string
    ageHours: number
    elapsedUs: number
    verified: { name: string, mode: number, modified: number, bytes: number, sha256?: string }[]
  }
}

export type Update = (action: string, data?: object) => void

export function stamp(iso: string) {
  return iso.slice(0, 16).replace('T', ' ') + ' UTC'
}

export function Warnings({ store }: { store: Store }) {
  const t = messages.get(useContext(Language))
  return <>
    {store.failed && <p role="alert">{t.failed}</p>}
    {store.app?.pruneFailed && <p role="alert">{t.pruneFailed}</p>}
    {(store.incomplete > 0 || store.corrupt > 0) && <p role="alert">{t.damage
      .replace('{incomplete}', String(store.incomplete)).replace('{corrupt}', String(store.corrupt))}</p>}
  </>
}

export function Recovery({ view, selected, update, reset }: {
  view: View, selected: string, update: Update, reset: () => void,
}) {
  const language = useContext(Language)
  const t = messages.get(language)
  const [accepted, setAccepted] = useState('')
  const [storeID, setStoreID] = useState(selected)
  const [pointID, setPointID] = useState('')
  const store = view.stores.find(s => s.id === storeID) ?? view.stores.find(s => s.points.length) ?? view.stores[0]
  const point = store.points.find(p => p.id === pointID) ?? store.points[0]
  const label = (id: string) => {
    const target = view.stores.find(s => s.id === id)
    if (target?.app) return target.app.name + ' · ' + target.app.scope
    return target?.plan ? t.target.replace('{id}', id) : id
  }
  const age = (hours: number) => t.age.replace('{hours}', String(hours))
  const { confirmation, restored } = view

  if (confirmation) return <div className={styles.card}>
    <h3>{t.replaceTitle.replace('{item}', confirmation.item)}</h3>
    <p>{label(confirmation.store)} · {stamp(confirmation.created)}</p>
    <p>{t[confirmation.destination]} / {confirmation.item}</p>
    <p className={styles.risk}>{t.warning}</p>
    <label className={styles.check}><input type="checkbox" checked={accepted === confirmation.token}
      onChange={event => setAccepted(event.target.checked ? confirmation.token : '')} />{t.accept}</label>
    <div className={styles.actions}>
      <button onClick={() => update('cancel', { token: confirmation.token })}>{t.cancel}</button>
      <button className={styles.replace} disabled={accepted !== confirmation.token}
        onClick={() => update('confirm', { token: confirmation.token, acknowledge: true })}>{t.replace}</button>
    </div>
  </div>

  if (restored) return <div className={styles.card}>
    <h3 role="status" className={styles.good}>{t.verified}</h3>
    <p>{label(restored.store)} → {t[restored.destination]} · {age(restored.ageHours)} · {
      new Intl.NumberFormat(language).format(restored.elapsedUs / 1000)} ms</p>
    <p>{t.proof}</p>
    {restored.verified.map(item => <div key={item.name} className={styles.file}>
      <strong>{item.name}</strong>
      <small>{item.mode.toString(8).padStart(4, '0')} · {new Date(item.modified * 1000).toISOString()
        .slice(0, 19).replace('T', ' ')} UTC{item.sha256 && ' · ' + item.bytes + ' B'}</small>
      {item.sha256 && <details><summary>SHA-256</summary><code>{item.sha256}</code></details>}
    </div>)}
    <div className={styles.actions}><button onClick={reset}>{t.another}</button></div>
  </div>

  function itemLabel(name: string) {
    if (name.includes('/')) return name
    const type = name === 'ledger.json' ? t.app : name === 'settings.json' ? t.settings : t.folder
    return type + ' · ' + name
  }

  return <form className={styles.card} onSubmit={event => {
    event.preventDefault()
    const { item, destination } = Object.fromEntries(new FormData(event.currentTarget))
    update('restore', { store: store.id, point: point.id, item, destination })
  }}>
    <div className={styles.fields}>
      <label>{t.from}<select value={store.id} onChange={event => {
        setStoreID(event.target.value)
        setPointID('')
      }}>
        {view.stores.map(s => <option key={s.id} value={s.id}>
          {label(s.id)}{!s.online ? ' · ' + t.offline : ''}
        </option>)}
      </select></label>
      {point && <label>{t.point}<select value={point.id} onChange={event => setPointID(event.target.value)}>
        {store.points.map((p, index) => <option key={p.id} value={p.id}>
          #{store.points.length - index} · {stamp(p.created)} · {age((Date.parse(view.hour) - Date.parse(p.created)) / 3600000)}
        </option>)}
      </select></label>}
    </div>
    <Warnings store={store} />
    {!point ? <p role="status">{store.online ? t.empty : t.offline}</p> : <>
      <div className={styles.fields}>
        <label>{t.item}<select name="item" key={point.id}>
          {point.items.map(item => <option key={item} value={item}>{itemLabel(item)}</option>)}
        </select></label>
        <label>{t.destination}<select name="destination" key={String(view.source)}>
          <option value="recovered">{t.recovered}</option>
          <option value="source" disabled={!view.source}>{t.source}</option>
        </select></label>
      </div>
      <div className={styles.row}>
        <details><summary>{t.items} ({point.items.length})</summary>
          {point.items.map(name => <div key={name}>{itemLabel(name)}</div>)}
        </details>
        <button className={styles.primary} type="submit">{t.restore}</button>
      </div>
    </>}
  </form>
}
