import { useContext, useEffect, useState } from 'react'
import { Language } from '../../i18n'
import { messages } from './messages'
import styles from './Window.module.css'

const pad = (value: number) => String(value).padStart(2, '0')

export default function Stopwatch() {
  const strings = messages.get(useContext(Language))
  const [elapsed, setElapsed] = useState(0)
  const [origin, setOrigin] = useState<number | null>(null)

  useEffect(() => {
    if (origin === null) return
    // Measure against the clock so delayed ticks do not accumulate drift.
    const timer = window.setInterval(() => setElapsed(performance.now() - origin), 100)
    return () => window.clearInterval(timer)
  }, [origin])

  function toggle() {
    if (origin === null) {
      setOrigin(performance.now() - elapsed)
    } else {
      setElapsed(performance.now() - origin)
      setOrigin(null)
    }
  }

  function reset() {
    setOrigin(null)
    setElapsed(0)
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
