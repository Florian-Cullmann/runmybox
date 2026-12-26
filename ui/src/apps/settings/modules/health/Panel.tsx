import { useContext } from 'react'
import { Health, healthGuidance, resourceName } from '../../../../desktop/health'
import { useDesktopPreferences } from '../../../../desktop/preferences'
import { Language } from '../../../../i18n'
import { Glyph, Layout, type Navigation } from '../../Layout'
import { messages } from './messages'
import styles from './Panel.module.css'

const icons = {
  space: 'M3 13l3-9h12l3 9M3 13h18v7H3zM6 16.5h1m3 0h1',
  drive: 'M5 3h14v18H5zM9 10a3 3 0 1 1 6 0 3 3 0 0 1-6 0M9 17h6',
  service: 'M2 12h5l3-8 4 16 3-8h5',
  update: 'M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4',
  backup: 'M3 5v5h5M3 10a9 9 0 1 1 1 7M12 7v5l3 2',
}

export default function Panel(navigation: Navigation) {
  const language = useContext(Language)
  const t = messages.get(language)
  const health = useContext(Health)
  const { preferences, updatePreferences } = useDesktopPreferences()
  const view = health?.view
  const error = health ? health.error : 'denied'
  const percent = new Intl.NumberFormat(language, { style: 'percent' })
  return <Layout {...navigation} links={[]} overview={() => health?.refresh()} locked={false}>
    <section className={styles.panel}>
      <header className={styles.row}>
        <h2>{t.title}</h2>
        {health && error !== 'denied' && <button onClick={health.refresh} disabled={health.busy}>{t.refresh}</button>}
      </header>
      {error && <p role="alert">{t[error]}</p>}
      {!view && !error && <p role="status">{t.loading}</p>}
      {health && view && <>
        <div className={styles.summary}>
          <span data-simulation={view.source === 'simulation'}>{t[view.source]}</span>
          <span>{t.thresholds}</span>
        </div>
        <ul className={styles.checks} aria-live="polite">
          {view.checks.map(check => {
            const { id, resource, level, changed } = check
            const event = { resource, level, source: view.source }
            const name = resourceName(language, event)
            const active = level === 'warning' || level === 'critical'
            return <li key={resource} data-level={level}>
              <div className={styles.row}>
                <strong><Glyph path={icons[resource]} />{name}</strong>
                <span className={styles.state}>{t[level]}</span>
              </div>
              {resource === 'space' && view.used !== undefined && <div className={styles.usage}>
                <div><div style={{ width: view.used + '%' }} /></div>
                {t.used.replace('{percent}', percent.format(view.used / 100))}
              </div>}
              {active && <p>{healthGuidance(language, event)}</p>}
              {changed && <div className={styles.details}>
                <time dateTime={new Date(changed).toISOString()}>
                  {new Date(changed).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' })}
                </time>
                {check.stale && <span>{t.stale}</span>}
                {check.acknowledged ? <span>{t.acknowledged}</span> :
                  active && id && <button aria-label={t.acknowledgeName.replace('{name}', name)}
                    disabled={health.busy || !!error || check.stale}
                    onClick={() => health.acknowledge(id)}>{t.acknowledge}</button>}
              </div>}
            </li>
          })}
        </ul>
        <label className={styles.delivery}>
          <input type="checkbox" checked={!preferences.muteHealth}
            onChange={event => updatePreferences({ muteHealth: !event.target.checked })} />
          <span>{t.delivery}<small>{t.local}</small></span>
        </label>
      </>}
    </section>
  </Layout>
}
