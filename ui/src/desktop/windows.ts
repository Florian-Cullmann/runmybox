import { useReducer, useRef } from 'react'
import { fit, type Bounds, type Mode, type Size } from './bounds'
import type { WindowSnapshot } from './app'
import { appName, type RegisteredApp } from './registry'

export interface WindowInstance {
  id: string
  app: RegisteredApp
  number: number
  slot: number
  normal: Bounds
  mode: Mode
  title?: string
  activation?: number
  initialState?: WindowSnapshot
  snapshot?: WindowSnapshot
}

export function windowLabel(win: WindowInstance, language: string) {
  return `${win.title ?? appName(win.app, language)} ${win.number}`
}

export interface Workspace {
  windows: WindowInstance[]
  stack: string[]
}

export type WindowEvent =
  | { type: 'open', instance: WindowInstance }
  | { type: 'focus' | 'minimize' | 'close', id: string }
  | { type: 'activate', id: string }
  | { type: 'title', id: string, title: string }
  | { type: 'place', id: string, mode: Mode, normal: Bounds }
  | { type: 'publish', id: string, snapshot: WindowSnapshot }

function update(state: Workspace, event: WindowEvent): Workspace {
  const { windows, stack } = state
  if (event.type === 'open') {
    return { windows: [...windows, event.instance], stack: [...stack, event.instance.id] }
  }

  // A late event from a closed window cannot affect its siblings or a later open.
  if (!windows.some(win => win.id === event.id)) return state
  const others = stack.filter(id => id !== event.id)
  switch (event.type) {
    case 'focus':
      return stack.at(-1) === event.id || !stack.includes(event.id) ? state : { windows, stack: [...others, event.id] }
    case 'minimize':
      return { windows, stack: others }
    case 'activate':
      return {
        stack: [...others, event.id],
        windows: windows.map(win => win.id === event.id ? { ...win, activation: (win.activation ?? 0) + 1 } : win),
      }
    case 'title':
      return { ...state, windows: windows.map(win => win.id === event.id ? { ...win, title: event.title } : win) }
    case 'close': {
      const remaining = windows.filter(win => win.id !== event.id)
      return {
        windows: remaining,
        stack: others,
      }
    }
    case 'place':
      return {
        stack,
        windows: windows.map(win => win.id === event.id ? { ...win, mode: event.mode, normal: event.normal } : win),
      }
    case 'publish':
      return {
        stack,
        windows: windows.map(win => win.id === event.id ? { ...win, snapshot: event.snapshot } : win),
      }
  }
}

export function useWindows(
  area: Size = { width: window.innerWidth, height: window.innerHeight },
  initial: Workspace = { windows: [], stack: [] },
) {
  const [workspace, dispatch] = useReducer(update, initial)
  const counts = useRef(new Map<string, number>())

  function open(app: RegisteredApp, initialState?: WindowSnapshot) {
    const last = counts.current.get(app.appId) ?? initial.windows.reduce((max, win) =>
      win.app.appId === app.appId ? Math.max(max, win.number) : max, 0)
    const number = last + 1
    counts.current.set(app.appId, number)
    const id = `${app.appId}-${number}`
    const used = new Set(workspace.windows.map(win => win.slot))
    let slot = 0
    while (used.has(slot)) slot++
    const preferred = app.initialSize ?? { width: 420, height: 276 }
    const offset = (slot % 7) * 32
    const normal = fit({
      ...preferred,
      left: Math.round((area.width - preferred.width) / 2) + offset,
      top: Math.round((area.height - preferred.height) / 2) + offset,
    }, area)
    dispatch({ type: 'open', instance: { id, number, slot, app, initialState, normal, mode: 'normal' } })
    return id
  }

  return { ...workspace, focusedId: workspace.stack.at(-1), open, dispatch }
}
