import { useContext, useEffect, useState } from 'react'
import type { AppWindowProps } from '../../desktop/app'
import { recover } from './recovery'
import { Language } from '../../i18n'
import { messages } from './messages'
import styles from './Window.module.css'

const pad = (value: number) => String(value).padStart(2, '0')

export default function Stopwatch({ initialState, services }: AppWindowProps) {
  const strings = messages.get(useContext(Language))
  const [initial] = useState(() => {
    const saved = initialState && recover(initialState)?.data
    if (!saved) return { elapsed: 0, origin: null }
    if (saved.started === null) return { elapsed: saved.elapsed, origin: null }
    const elapsed = saved.elapsed + Math.max(0, Date.now() - saved.started)
    return { elapsed, origin: performance.now() - elapsed }
  })
  const [elapsed, setElapsed] = useState(initial.elapsed)
  const [origin, setOrigin] = useState(initial.origin)

  useEffect(() => {
    if (origin === null) return
    // Measure against the clock so delayed ticks do not accumulate drift.
    const timer = window.setInterval(() => setElapsed(performance.now() - origin), 100)
    return () => window.clearInterval(timer)
  }, [origin])

  function toggle() {
    if (origin === null) {
      setOrigin(performance.now() - elapsed)
      services.publishState({ version: 1, data: { elapsed, started: Date.now() } })
    } else {
      const paused = performance.now() - origin
      setElapsed(paused)
      setOrigin(null)
      services.publishState({ version: 1, data: { elapsed: paused, started: null } })
    }
  }

  function reset() {
    setOrigin(null)
    setElapsed(0)
    services.publishState({ version: 1, data: { elapsed: 0, started: null } })
  }

  const seconds = Math.floor(elapsed / 1000)
  const idle = origin === null && elapsed === 0
  return (
    <div className={styles.watch}>
      <div role="timer" aria-label={strings.elapsed} className={styles.time}>
        {pad(Math.floor(seconds / 60))}:{pad(seconds % 60)}<span>.{Math.floor(elapsed / 100) % 10}</span>
      </div>
      <div className={styles.controls}>
        <button onClick={toggle}>
          {origin !== null ? strings.pause : idle ? strings.start : strings.resume}
        </button>
        <button onClick={reset} disabled={idle}>{strings.reset}</button>
      </div>
    </div>
  )
}
