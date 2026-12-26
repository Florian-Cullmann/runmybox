import { useContext, useEffect, useState } from 'react'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import { messages } from './messages'
import styles from './Window.module.css'

interface Row { pid: number, state: 'running' | 'sleeping' | 'stopped' }
type Result = Row[] | 'loading' | 'failed' | 'denied'

function parse(value: unknown): Row[] {
  if (!Array.isArray(value) || value.length > 256) throw new Error()
  const seen = new Set<number>()
  return value.map(({ pid, state }) => {
    if (!Number.isSafeInteger(pid) || pid <= 0 || seen.has(pid) ||
      !['running', 'sleeping', 'stopped'].includes(state)) throw new Error()
    seen.add(pid)
    return { pid, state }
  })
}

export default function ProcessViewer() {
  const token = useContext(SessionToken)
  const t = messages.get(useContext(Language))
  const [revision, retry] = useState(0)
  const [result, setResult] = useState<Result>('loading')

  useEffect(() => {
    if (!token) { setResult('denied'); return }
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    async function read(csrf: string) {
      try {
        const response = await fetch('/api/v1/operator/processes', {
          headers: { 'X-CSRF-Token': csrf }, cache: 'no-store', redirect: 'error',
          signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5000)]),
        })
        const rows: Result = response.status === 200 ? parse(await response.json())
          : [401, 403].includes(response.status) ? 'denied' : 'failed'
        if (!controller.signal.aborted) {
          setResult(rows)
          if (Array.isArray(rows)) timer = setTimeout(() => read(csrf), 2000)
        }
      } catch {
        if (!controller.signal.aborted) setResult('failed')
      }
    }
    setResult('loading')
    void read(token)
    return () => { controller.abort(); clearTimeout(timer) }
  }, [revision, token])

  return <section className={styles.window}>
    <div className={styles.bar}>
      <strong>{t.scope}</strong>
      <button type="button" disabled={result === 'loading'} onClick={() => retry(v => v + 1)}>{t.refresh}</button>
    </div>
    {typeof result === 'string' ? <p role="status">{t[result]}</p> :
      result.length === 0 ? <p role="status">{t.empty}</p> :
      <table aria-label={t.caption}>
        <thead><tr><th scope="col">{t.pid}</th><th scope="col">{t.state}</th></tr></thead>
        <tbody>{result.map(row => <tr key={row.pid}>
          <td>{row.pid}</td><td><span className={styles[row.state]}>{t[row.state]}</span></td>
        </tr>)}</tbody>
      </table>}
  </section>
}
