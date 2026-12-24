import { useReducer, useRef } from 'react'
import type { WindowSnapshot } from './app'
import { appName, type RegisteredApp } from './registry'

export interface WindowInstance {
  id: string
  app: RegisteredApp
  number: number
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
  focusedId?: string
}

export type WindowEvent =
  | { type: 'open', instance: WindowInstance }
  | { type: 'focus' | 'close', id: string }
  | { type: 'activate', id: string }
  | { type: 'title', id: string, title: string }
  | { type: 'publish', id: string, snapshot: WindowSnapshot }

function update(state: Workspace, event: WindowEvent): Workspace {
  const { windows, focusedId } = state
  if (event.type === 'open') {
    return { windows: [...windows, event.instance], focusedId: event.instance.id }
  }

  // A late event from a closed window cannot affect its siblings or a later open.
  if (!windows.some(win => win.id === event.id)) return state
  switch (event.type) {
    case 'focus':
      return focusedId === event.id ? state : { windows, focusedId: event.id }
    case 'activate':
      return {
        focusedId: event.id,
        windows: windows.map(win => win.id === event.id ? { ...win, activation: (win.activation ?? 0) + 1 } : win),
      }
    case 'title':
      return { ...state, windows: windows.map(win => win.id === event.id ? { ...win, title: event.title } : win) }
    case 'close': {
      const remaining = windows.filter(win => win.id !== event.id)
      return {
        windows: remaining,
        focusedId: event.id === focusedId ? remaining.at(-1)?.id : focusedId,
      }
    }
    case 'publish':
      return {
        focusedId,
        windows: windows.map(win => win.id === event.id ? { ...win, snapshot: event.snapshot } : win),
      }
  }
}

export function useWindows() {
  const [workspace, dispatch] = useReducer(update, { windows: [] })
  const counts = useRef(new Map<string, number>())

  function open(app: RegisteredApp, initialState?: WindowSnapshot) {
    const number = (counts.current.get(app.appId) ?? 0) + 1
    counts.current.set(app.appId, number)
    const id = `${app.appId}-${number}`
    dispatch({ type: 'open', instance: { id, number, app, initialState } })
    return id
  }

  return { ...workspace, open, dispatch }
}
