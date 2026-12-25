import { useContext, useEffect, useRef, useState, type PointerEvent } from 'react'
import { Language } from '../../i18n'
import type { Size } from '../bounds'
import { messages } from '../messages'
import { useDesktopPreferences } from '../preferences'
import { clockBounds, type Position } from './placement'
import styles from './ClockWidget.module.css'

export function CalendarFace({ now }: { now: Date }) {
  const language = useContext(Language)
  const t = messages.get(language)
  if (!Number.isFinite(now.getTime())) return <span role="status">{t.clockUnavailable}</span>
  const date = now.toLocaleDateString(language, { weekday: 'long', month: 'long', day: 'numeric' })
  const dayFormat = new Intl.DateTimeFormat(language, { weekday: 'narrow' })
  const monday = (now.getDay() + 6) % 7
  return <>
    <time dateTime={now.toISOString()}>
      <b>{now.toLocaleTimeString(language, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })}</b>
      {date}
    </time>
    <div className={styles.week} aria-hidden="true">
      {Array.from({ length: 7 }, (_, index) => {
        const day = new Date(now)
        day.setDate(day.getDate() - monday + index)
        return <span key={index} data-today={index === monday}>
          <small>{dayFormat.format(day)}</small><b>{day.getDate()}</b>
        </span>
      })}
    </div>
  </>
}

const directions: Record<string, [number, number]> = {
  ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1],
}

export function ClockWidget({ area, position }: { area: Size, position: Position }) {
  const { updatePreferences } = useDesktopPreferences()
  const t = messages.get(useContext(Language))
  const [now, setNow] = useState(() => new Date())
  const drag = useRef<{ pointer: number, x: number, y: number }>(null)
  const [preview, setPreview] = useState<Position>()
  const box = clockBounds(area, preview ?? position)

  useEffect(() => {
    const refresh = () => setNow(new Date())
    const delay = 60000 - (now.getTime() % 60000 || 0)
    const timer = window.setTimeout(refresh, delay)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [now])

  function cancel() {
    drag.current = null
    setPreview(undefined)
  }

  function commit(value: Position) {
    const { left, top } = clockBounds(area, value)
    cancel()
    updatePreferences({ clock: { left, top } })
  }

  function offset(event: PointerEvent<HTMLButtonElement>) {
    const origin = drag.current
    if (origin?.pointer !== event.pointerId) return
    return { left: event.clientX - origin.x, top: event.clientY - origin.y }
  }

  if (box.width < 160 || box.height < 95) return null
  return (
    <aside className={styles.widget} aria-label={t.clockWidget} style={box} data-dragging={!!preview}>
      <CalendarFace now={now} />
      <button type="button" className={styles.move} aria-label={t.moveClock} title={t.moveClock}
        onPointerDown={event => {
          if (event.button !== 0 || drag.current) return
          event.currentTarget.setPointerCapture(event.pointerId)
          drag.current = { pointer: event.pointerId, x: event.clientX - box.left, y: event.clientY - box.top }
        }}
        onPointerMove={event => {
          const value = offset(event)
          if (value) setPreview(value)
        }}
        onPointerUp={event => {
          const value = offset(event)
          if (value && (value.left !== box.left || value.top !== box.top || preview)) commit(value)
          else cancel()
        }}
        onPointerCancel={cancel} onLostPointerCapture={cancel}
        onKeyDown={event => {
          if (event.key === 'Escape') cancel()
          const step = directions[event.key]
          if (!step || drag.current) return
          event.preventDefault()
          const scale = event.shiftKey ? 1 : 16
          commit({ left: box.left + step[0] * scale, top: box.top + step[1] * scale })
        }} />
      <button type="button" className={styles.remove} title={t.removeClock} aria-label={t.removeClock}
        onClick={() => updatePreferences({ clock: undefined })}>
        <svg aria-hidden="true" width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor"
          strokeWidth="1.5" strokeLinecap="round"><path d="M4 4l8 8m0-8-8 8" /></svg>
      </button>
    </aside>
  )
}
