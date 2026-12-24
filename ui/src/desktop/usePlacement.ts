import { useRef, useState, type PointerEvent } from 'react'
import { fit, place, resize, snapAt, type Bounds, type Edge, type Mode, type Size } from './bounds'

interface Gesture {
  pointer: number
  edge?: Edge
  start: Bounds
  x: number
  y: number
}

export function usePlacement(area: Size, slot: number, preferred: Size = { width: 420, height: 276 }) {
  const [normal, setNormal] = useState<Bounds>()
  const [mode, setMode] = useState<Mode>('normal')
  const [drag, setDrag] = useState<{ box: Bounds, target: Mode }>()
  const gesture = useRef<Gesture>(null)
  const offset = (slot % 7) * 32
  const base = normal ?? {
    ...preferred,
    left: Math.round((area.width - preferred.width) / 2) + offset,
    top: Math.round((area.height - preferred.height) / 2) + offset,
  }
  // Project stored bounds onto the current workspace without overwriting restore bounds.
  const layout = area.width < 572 && (mode === 'left' || mode === 'right') ? 'maximized' : mode
  const box = place(layout, area, base)

  function begin(event: PointerEvent<HTMLElement>, edge?: Edge) {
    if (event.button !== 0 || !event.isPrimary || (event.target as Element).closest('button, label')) return
    event.preventDefault()
    event.currentTarget.setPointerCapture(event.pointerId)
    let start = box
    if (mode !== 'normal') {
      const restore = fit(base, area)
      start = { ...restore, top: box.top, left: event.clientX - (event.clientX - box.left) * restore.width / box.width }
    }
    gesture.current = { pointer: event.pointerId, edge, start, x: event.clientX, y: event.clientY }
  }

  function position(event: PointerEvent<HTMLElement>) {
    const current = gesture.current
    if (!current || event.pointerId !== current.pointer) return
    const { start, x, y, edge } = current
    const dx = event.clientX - x
    const dy = event.clientY - y
    if (!drag && Math.abs(dx) + Math.abs(dy) < 3) return
    if (edge) return { box: resize(start, edge, dx, dy, area), target: 'normal' as const }
    return {
      box: fit({ ...start, left: start.left + dx, top: start.top + dy }, area),
      target: snapAt(event.clientX, event.clientY, area),
    }
  }

  function cancel() {
    gesture.current = null
    setDrag(undefined)
  }

  return {
    box: drag?.box ?? box,
    normal: mode === 'normal',
    hint: drag && drag.target !== 'normal' ? place(drag.target, area, base) : undefined,
    toggle: () => setMode(mode === 'normal' ? 'maximized' : 'normal'),
    begin,
    handlers: {
      onPointerMove(event: PointerEvent<HTMLElement>) {
        if (gesture.current) setDrag(position(event))
      },
      onPointerUp(event: PointerEvent<HTMLElement>) {
        if (gesture.current?.pointer !== event.pointerId) return
        const result = position(event)
        if (result) {
          if (result.target === 'normal') setNormal(result.box)
          setMode(result.target)
        }
        cancel()
      },
      onLostPointerCapture: cancel,
      onPointerCancel: cancel,
    },
  }
}
