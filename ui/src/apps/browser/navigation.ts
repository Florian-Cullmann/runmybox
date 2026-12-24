import survey from './examples/survey.html?url&no-inline'
import equipment from './examples/equipment.html?url&no-inline'

export const standalone = '/src/apps/browser/examples/standalone.html'
export const examples = [
  { path: survey, key: 'guide' },
  { path: equipment, key: 'list' },
  ...import.meta.env.DEV ? [{ path: standalone, key: 'standalone' } as const] : [],
] as const

export function address(input: string, origin: string) {
  try {
    const url = new URL(input.trim())
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return
    if (url.origin === origin && !examples.some(example => new URL(example.path, origin).href === url.href)) return
    return url.href
  } catch {
    return undefined
  }
}

export interface Navigation {
  pages: string[]
  position: number
}

export function navigate(state: Navigation, target: string | number): Navigation {
  if (typeof target === 'number') {
    const position = state.position + target
    return position < 0 || position >= state.pages.length ? state : { ...state, position }
  }
  const pages = [...state.pages.slice(0, state.position + 1), target]
  return { pages, position: pages.length - 1 }
}
