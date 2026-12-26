import { useContext, useEffect, useRef, useState } from 'react'
import { SessionToken } from '../../../../desktop/SessionToken'
import { Language } from '../../../../i18n'
import { Glyph, Layout, type Navigation } from '../../Layout'
import { messages } from './messages'
import styles from './Panel.module.css'

interface State {
  current: string
  previous?: string
  failed?: string
  interrupted?: boolean
  health: 'ready'
}
interface Proposal { target: string, token: string, size: number, sha256: string }

const problems = {
  ACCESS_DENIED: 'denied', UPDATES_DISABLED: 'disabled', INVALID_PACKAGE: 'invalid',
  INVALID_SIGNATURE: 'signature', INCOMPATIBLE: 'compatibility', WRONG_VERSION: 'sequence',
  NOT_ENOUGH_SPACE: 'space', UPDATE_CHANGED: 'changed',
} as const
type Failure = typeof problems[keyof typeof problems] | 'unavailable' | 'uncertain'
type Action = 'review' | 'install' | 'cancel' | ''

export default function Panel(navigation: Navigation) {
  const language = useContext(Language)
  const t = messages.get(language)
  const session = useContext(SessionToken)
  const [state, setState] = useState<State>()
  const [plan, setPlan] = useState<Proposal>()
  const [problem, setProblem] = useState<Failure>()
  const [busy, setBusy] = useState(false)
  const [restart, setRestart] = useState(false)
  const file = useRef<HTMLInputElement>(null)
  const operation = useRef<AbortController | null>(null)

  async function send(action: Action = '', data?: File) {
    if (!session || operation.current) return
    const controller = new AbortController()
    operation.current = controller
    setBusy(true)
    setProblem(undefined)
    try {
      const result = await fetch('/api/v1/system/updates' + (action ? '/' + action : ''), {
        method: action ? 'POST' : 'GET', cache: 'no-store',
        headers: { 'X-CSRF-Token': session, 'Content-Type': data ? 'application/octet-stream' : 'application/json' },
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(90000)]),
        body: data ?? (action ? JSON.stringify({ token: plan?.token }) : undefined),
      })
      if (result.status === 401) location.replace('/login?expired')
      const body = await result.json()
      if (controller.signal.aborted) return
      setPlan(undefined)
      if (!result.ok) {
        setProblem(problems[body.code as keyof typeof problems] ?? 'unavailable')
        if (!action || result.status === 403 || result.status === 401) setState(undefined)
      } else if (action === 'review') setPlan(body)
      else if (action === 'install') setRestart(true)
      else if (!action) setState(body)
    } catch {
      if (!controller.signal.aborted) {
        setPlan(undefined)
        setProblem(action === 'install' ? 'uncertain' : 'unavailable')
        setState(undefined)
      }
    } finally {
      if (!controller.signal.aborted) {
        operation.current = null
        setBusy(false)
      }
    }
  }

  useEffect(() => {
    setState(undefined)
    setPlan(undefined)
    setRestart(false)
    if (session) void send()
    else setProblem('disabled')
    return () => { operation.current?.abort(); operation.current = null }
  }, [session])

  return <Layout {...navigation} links={[]} overview={() => {}} locked={busy}>
    <section className={styles.panel}>
      <header><h2>{t.title}</h2>{state && <span className={styles.badge}>{t.review}</span>}</header>
      {restart ? <div className={styles.card}>
        <p role="status">{t.restarting}</p>
        <a href="/login">{t.signin}</a>
      </div> : <>
        {problem && <p role="alert">{t[problem]}</p>}
        {!state && busy && <p role="status">{t.loading}</p>}
        {!state && session && problem && problem !== 'denied' && problem !== 'disabled' &&
          <button onClick={() => send()}>{t.refresh}</button>}
        {state && <>
          {state.failed && <p role="alert">{(state.interrupted ? t.interrupted : t.failed).replace('{version}', state.failed)}</p>}
          <div className={styles.card}>
            <div className={styles.line}>
              <strong>RunMyBox {state.current}</strong>
              <span className={styles.good}><Glyph path="M4 12l5 5L20 6" />{t.ready}</span>
            </div>
            <div className={styles.line}>
              <span>{t.current}</span>
              {state.previous && <span>{t.previous} · {state.previous}</span>}
            </div>
          </div>
          {plan ? <div className={styles.card}>
            <div className={styles.line}>
              <strong>{t.target} · {plan.target}</strong>
              <span className={styles.good}><Glyph path="M4 12l5 5L20 6" />{t.verified}</span>
            </div>
            <dl>
              <dt>{t.size}</dt><dd>{(plan.size / 1048576).toLocaleString(language, { maximumFractionDigits: 1 })} MiB</dd>
              <dt>{t.changes}</dt><dd>{t.none}</dd>
            </dl>
            <details><summary>{t.digest}</summary><code>{plan.sha256}</code></details>
            <p className={styles.notice}>{t.notice}</p>
            <footer>
              <button disabled={busy} onClick={() => send('cancel')}>{t.cancel}</button>
              <button className={styles.primary} disabled={busy} onClick={() => send('install')}>{t.install}</button>
            </footer>
          </div> : <div className={styles.card}>
            <p>{t.offline}</p>
            <input ref={file} type="file" accept=".rmb" hidden onChange={event => {
              const selected = event.currentTarget.files?.[0]
              event.currentTarget.value = ''
              if (!selected) return
              if (selected.size > 24 * 1048576 || selected.size === 0) setProblem('invalid')
              else void send('review', selected)
            }} />
            <button disabled={busy} onClick={() => file.current?.click()}>{busy ? t.check : t.choose}</button>
          </div>}
        </>}
      </>}
    </section>
  </Layout>
}
