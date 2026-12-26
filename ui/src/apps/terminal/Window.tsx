import { useContext, useEffect, useRef, useState } from 'react'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import { commands, connect, Denied, type Connection } from './api'
import { messages } from './messages'
import styles from './Window.module.css'

type Status = 'intro' | 'connecting' | 'connected' | 'ended' | 'denied' | 'failed'
interface Line { label: string, output: string }

export default function Terminal() {
  const t = messages.get(useContext(Language))
  const token = useContext(SessionToken)
  const [status, setStatus] = useState<Status>('intro')
  const [lines, setLines] = useState<Line[]>([])
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [invalid, setInvalid] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const log = useRef<HTMLDivElement>(null)
  const current = useRef<Connection | null>(null)
  const generation = useRef(0)

  function end(next: Status) {
    ++generation.current
    const session = current.current
    current.current = null
    void session?.close().catch(() => {})
    setText('')
    setBusy(false)
    setInvalid(false)
    setLines([])
    setStatus(next)
  }

  useEffect(() => {
    setStatus(token ? 'intro' : 'denied')
    return () => end('ended')
  }, [token])

  // Access loss or a stale reference clears the screen. A restored window
  // never connects on its own or inherits another window's output.
  useEffect(() => {
    const session = current.current
    if (status !== 'connected' || !session) return
    let cancelled = false
    let timer: ReturnType<typeof setTimeout>
    async function check() {
      if (cancelled || session !== current.current) return
      try {
        await session!.check()
        if (!cancelled) timer = setTimeout(check, 2000)
      } catch (error) {
        if (!cancelled && session === current.current) end(error instanceof Denied ? 'denied' : 'failed')
      }
    }
    timer = setTimeout(check, 2000)
    return () => { cancelled = true; clearTimeout(timer) }
  }, [status])

  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight
    if (status === 'connected' && !busy) input.current?.focus()
  }, [status, busy, lines])

  async function open() {
    if (!token || status === 'connecting' || status === 'connected') return
    const pending = ++generation.current
    setStatus('connecting')
    try {
      const session = await connect(token)
      if (pending !== generation.current) {
        void session.close().catch(() => {})
        return
      }
      current.current = session
      setStatus('connected')
    } catch (error) {
      if (pending === generation.current) end(error instanceof Denied ? 'denied' : 'failed')
    }
  }

  async function run(value: string) {
    const session = current.current
    if (!session || busy) return
    const cmd = commands.find(([label]) => label === value.trim())
    setInvalid(!cmd)
    setText('')
    if (!cmd) return
    setBusy(true)
    try {
      const output = await session.run(cmd[1])
      if (session === current.current) {
        setLines(previous => [...previous.slice(-39), { label: cmd[0], output }])
        setBusy(false)
      }
    } catch (error) {
      if (session === current.current) end(error instanceof Denied ? 'denied' : 'failed')
    }
  }

  return <section className={styles.window}>
    <div className={styles.bar}>
      <strong>{t.scope}</strong>
      {status === 'connected'
        ? <button onClick={() => end('ended')}>{t.disconnect}</button>
        : <button disabled={!token || status === 'connecting'} onClick={open}>{t.connect}</button>}
    </div>
    <div className={styles.body}>
      <div className={styles.log} role="log" aria-label={t.history} ref={log}>
        <p role="status">{t[status]}</p>
        {lines.map(({ label, output }, n) => <div key={n}>
          <div><b>$</b> {label}</div>{output && <pre>{output}</pre>}
        </div>)}
        {invalid && <p role="alert">{t.unknown}</p>}
      </div>
      {status === 'connected' &&
        <form onSubmit={event => { event.preventDefault(); void run(text) }}>
          <b aria-hidden="true">$</b>
          <input ref={input} aria-label={t.command} autoCapitalize="off" autoCorrect="off" autoComplete="off"
            spellCheck={false} maxLength={48} readOnly={busy} value={text}
            onChange={event => setText(event.target.value)} />
          <button disabled={busy || !text.trim()}>{t.run}</button>
        </form>}
    </div>
    <div role="group" aria-label={t.actions} className={styles.commands}>
      {commands.map(([label]) =>
        <button key={label} disabled={busy || status !== 'connected'} onClick={() => run(label)}>{label}</button>)}
    </div>
  </section>
}
