import { useReducer, useRef } from 'react'
import type { WindowSnapshot } from './app'
import { appName, type RegisteredApp } from './registry'

export interface WindowInstance {
  id: string
  app: RegisteredApp
  number: number
  slot: number
  title?: string
  activation?: number
  initialState?: WindowSnapshot
  snapshot?: WindowSnapshot
}

export function windowLabel(win: WindowInstance, language: string) {
  return `${win.title ?? appName(win.app, language)} ${win.number}`
}

interface Workspace {
  windows: WindowInstance[]
  stack: string[]
}

export type WindowEvent =
  | { type: 'open', instance: WindowInstance }
  | { type: 'focus' | 'minimize' | 'close', id: string }
  | { type: 'activate', id: string }
  | { type: 'title', id: string, title: string }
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
    case 'publish':
      return {
        stack,
        windows: windows.map(win => win.id === event.id ? { ...win, snapshot: event.snapshot } : win),
      }
  }
}

export function useWindows() {
  const [workspace, dispatch] = useReducer(update, { windows: [], stack: [] })
  const counts = useRef(new Map<string, number>())

  function open(app: RegisteredApp, initialState?: WindowSnapshot) {
    const number = (counts.current.get(app.appId) ?? 0) + 1
    counts.current.set(app.appId, number)
    const id = `${app.appId}-${number}`
    const used = new Set(workspace.windows.map(win => win.slot))
    let slot = 0
    while (used.has(slot)) slot++
    dispatch({ type: 'open', instance: { id, number, slot, app, initialState } })
    return id
  }

  return { ...workspace, focusedId: workspace.stack.at(-1), open, dispatch }
}
