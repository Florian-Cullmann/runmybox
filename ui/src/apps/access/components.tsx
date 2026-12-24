import { useContext } from 'react'
import { Language } from '../../i18n'
import type { Review } from './access'
import { messages } from './messages'
import styles from './Window.module.css'

const icons = {
  users: 'M15 20v-1a6 5 0 0 0-12 0v1M9 4a3.5 3.5 0 1 0 .1 0M16 5a3 3 0 0 1 0 6m1 3q5 1 5 6',
  folder: 'M2 7V5a1 1 0 0 1 1-1h6l3 3h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2ZM2 9h20',
  plus: 'M5 12h14M12 5v14',
  home: 'm2 11 10-9 10 9M5 9v12h5v-6h4v6h5V9',
  refresh: 'M20 5v6h-6m6-1a8 8 0 1 0-1 7',
  lock: 'M7 10V7a5 5 0 1 1 10 0v3M5 10h14v11H5zM12 14v3',
}

export function SymbolIcon({ name }: { name: keyof typeof icons }) {
  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"
    strokeLinecap="round" strokeLinejoin="round" width="18" height="18" aria-hidden="true">
    <path d={icons[name]} />
  </svg>
}

export function Person({ name, detail }: { name: string, detail?: string }) {
  return <>
    <span className={styles.avatar} data-tone={name.charCodeAt(0) % 2} aria-hidden="true">{name[0].toUpperCase()}</span>
    <div className={styles.details}><strong>{name}</strong>{detail && <small>{detail}</small>}</div>
  </>
}

interface ImpactProps { review: Review, decide(confirm: boolean): void, busy: boolean }

export function Impact({ review, decide, busy }: ImpactProps) {
  const t = messages.get(useContext(Language))
  const title = review.action === 'membership' ? t.reviewGroup : review.action === 'disable' ? t.reviewDisable : t.reviewEnable
  return (
    <div className={styles.impact} role="group" aria-label={t.review}
      onKeyDown={event => { if (!busy && event.key === 'Escape') decide(false) }}>
      <div className={styles.list}>
        <h3>{title}</h3>
        {review.folders.map(folder => (
          <div className={styles.target} key={folder.id}>
            <SymbolIcon name={folder.private ? 'lock' : 'folder'} />
            {folder.private ? t.private : t.shared} · {folder.name}
          </div>
        ))}
        <h4>{t.affected} · {review.gain.length + review.lose.length}</h4>
        {(['lose', 'gain'] as const).map(kind => review[kind].map(name =>
          <div key={name} className={styles.row}>
            <Person name={name} /><span className={styles.tag} data-kind={kind}>{t[kind]}</span>
          </div>,
        ))}
        {review.lose.length > 0 && <p className={styles.caution}>{t.signedOut}</p>}
        {review.action === 'enable' && <p>{t.restored}</p>}
      </div>
      <div className={styles.actions}>
        <button autoFocus disabled={busy} onClick={() => decide(false)}>{t.cancel}</button>
        <button className={styles.primary} disabled={busy} onClick={() => decide(true)}>{t.confirm}</button>
      </div>
    </div>
  )
}
