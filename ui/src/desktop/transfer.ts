import { createContext, useContext, useEffect, useRef, useState, type PointerEvent } from 'react'

export interface Transfer {
  mode: 'copy' | 'move'
  source: string
  items: { id: string, text?: string }[]
}

export function asText(transfer?: Transfer) {
  if (!transfer?.items.length || transfer.items.some(item => item.text === undefined)) return
  return transfer.items.map(item => item.text).join('\n')
}

type Receiver = (payload: Transfer) => void

// Only mounted components in this desktop can receive a transfer.
export function useDesktopTransfer() {
  const [clipboard, copy] = useState<Transfer>()
  const targets = useRef(new WeakMap<Element, Receiver>())
  function bind<T extends HTMLElement>(receive: (data: Transfer, target: T) => void) {
    return (target: T | null) => {
      if (!target) return
      targets.current.set(target, data => receive(data, target))
      return () => { targets.current.delete(target) }
    }
  }
  function find(x: number, y: number) {
    let element = document.elementFromPoint(x, y)
    while (element && !targets.current.has(element)) element = element.parentElement
    return element
  }
  function send(target: Element, data: Transfer) {
    targets.current.get(target)?.(data)
  }
  return { clipboard, copy, bind, find, send }
}

export const Transfers = createContext<ReturnType<typeof useDesktopTransfer> | null>(null)

export function useTransfer() {
  const shared = useContext(Transfers)
  const standalone = useDesktopTransfer()
  return shared ?? standalone
}

export function useDrag(bridge: ReturnType<typeof useTransfer>,
                        resolveMode: (data: Transfer, target: Element) => Transfer['mode'] = data => data.mode) {
  const start = useRef<{ id: number, x: number, y: number, data: Transfer }>(null)
  const hover = useRef<Element>(null)
  const [hint, setHint] = useState<{ x: number, y: number, mode: Transfer['mode'] }>()
  const suppressClick = useRef(false)

  function clear() {
    start.current = null
    hover.current?.removeAttribute('data-drop-target')
    hover.current = null
    setHint(undefined)
  }

  useEffect(() => {
    function escape(event: KeyboardEvent) {
      if (event.key === 'Escape') clear()
    }
    window.addEventListener('keydown', escape)
    window.addEventListener('blur', clear)
    return () => {
      hover.current?.removeAttribute('data-drop-target')
      window.removeEventListener('keydown', escape)
      window.removeEventListener('blur', clear)
    }
  }, [])

  function begin(event: PointerEvent<HTMLElement>, data: Transfer) {
    if (event.button !== 0 || !event.isPrimary) return
    suppressClick.current = false
    start.current = { id: event.pointerId, x: event.clientX, y: event.clientY, data }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function modeFor(event: PointerEvent, target: Element, data: Transfer) {
    return event.altKey || event.ctrlKey || target.hasAttribute('data-import') ? 'copy' : resolveMode(data, target)
  }

  function move(event: PointerEvent) {
    const from = start.current
    if (!from || event.pointerId !== from.id) return
    const { clientX: x, clientY: y } = event
    if (!suppressClick.current && Math.hypot(x - from.x, y - from.y) < 5) return
    suppressClick.current = true
    const target = bridge.find(x, y)
    if (hover.current !== target) {
      hover.current?.removeAttribute('data-drop-target')
      target?.setAttribute('data-drop-target', '')
      hover.current = target
    }
    setHint(target ? { x, y, mode: modeFor(event, target, from.data) } : undefined)
  }

  function finish(event: PointerEvent) {
    const from = start.current
    if (!from || event.pointerId !== from.id) return
    const target = hover.current
    if (target && target === bridge.find(event.clientX, event.clientY)) {
      bridge.send(target, { ...from.data, mode: modeFor(event, target, from.data) })
    }
    clear()
  }

  return { begin, move, finish, clear, hint, suppressClick }
}
