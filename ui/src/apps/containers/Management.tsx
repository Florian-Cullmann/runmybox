import { useContext, useState } from 'react'
import { Language } from '../../i18n'
import type { Command, Diagnostics, Instance, Mappings, Operation, Outcome } from './api'
import { messages } from './messages'
import styles from './Window.module.css'

interface Actions { item: Instance, run(command?: Command): void }

export function MappingSummary({ mappings }: { mappings: Mappings }) {
  const t = messages.get(useContext(Language))
  return <>
    {mappings.volume ? t.privateVolume : t.noVolume}
    {' · '}{mappings.port ? `${t.guestOnly} · 127.0.0.1:${mappings.port}/health` : t.isolated}
  </>
}

export function MappingForm({ item, run }: Actions) {
  const t = messages.get(useContext(Language))
  const [volume, setVolume] = useState(item.mappings.volume)
  const [port, setPort] = useState(item.mappings.port)
  return <details>
    <summary>{t.mappings}</summary>
    <div className={styles.mappingForm}>
      <label>{t.storage}
        <select value={volume} onChange={event => setVolume(event.target.value === 'private' ? 'private' : '')}>
          <option value="">{t.noVolume}</option>
          <option value="private">{t.privateVolume}</option>
        </select>
      </label>
      <label>{t.network}
        <select value={port} onChange={event => setPort(Number(event.target.value))}>
          <option value={0}>{t.isolated}</option>
          {Array.from({ length: 8 }, (_, i) => <option key={i} value={18080 + i}>127.0.0.1:{18080 + i}</option>)}
        </select>
      </label>
    </div>
    <p>{t.retention}</p>
    <button disabled={port === item.mappings.port && volume === item.mappings.volume}
      onClick={() => run({ action: 'configure', target: item.id, mappings: { volume, port } })}>{t.reviewMappings}</button>
  </details>
}

export interface Inspection {
  target: string
  data: Diagnostics
  operation?: Operation
  outcome?: Outcome
}

export function Inspector({ item, run, inspection, sample }: Actions & { inspection: Inspection, sample?: string }) {
  const language = useContext(Language)
  const t = messages.get(language)
  const { data, operation, outcome } = inspection
  const numbers = new Intl.NumberFormat(language, { maximumFractionDigits: 2 })
  return <>
    <div className={styles.toolbar}>
      <button onClick={() => run()}>‹ {t.services}</button>
      <button className={styles.refresh} onClick={() => run({ action: 'inspect', target: item.id })}>{t.refresh}</button>
    </div>
    <section>
      <h3>{t.diagnostics} · app {item.uid} · {item.owner}</h3>
      <p><MappingSummary mappings={item.mappings} /></p>
      <div className={styles.metrics}>
        <div>{t.cpu}<strong>{numbers.format(data.cpu)} %</strong></div>
        <div>{t.memory}<strong>{numbers.format(data.memoryMiB)} / 128 MiB</strong></div>
        <div>{t.processes}<strong>{data.processes} / 64</strong></div>
      </div>
      <h4>{t.logs}</h4>
      <ol className={styles.log}>
        {data.logs.length === 0 && <li>{t.emptyLog}</li>}
        {data.logs.map(({ time, event }, index) => <li key={index}>
          <time dateTime={time}>{new Date(time).toLocaleTimeString(language)}</time>{t[event]}
        </li>)}
      </ol>
      {item.definition.services.app.image === sample && <>
        <h4>{t.console}</h4>
        <div className={styles.row}>
          {(['health', 'storage'] as const).map(probe =>
            <button key={probe} onClick={() => run({ action: 'console', target: item.id, operation: probe })}>
              {probe === 'health' ? t.checkHealth : t.checkStorage}
            </button>)}
          <code role="status">{outcome && `$ ${operation} → ${t[outcome]}`}</code>
        </div>
      </>}
    </section>
  </>
}
