import type { WindowSnapshot } from './app'
import type { Bounds, Mode } from './bounds'
import type { RegisteredApp } from './registry'
import type { DesktopPreferences } from './preferences'
import type { Workspace } from './windows'

interface SavedWindow {
  appId: string
  number: number
  normal: Bounds
  mode: Mode
  layer: number
  context?: WindowSnapshot
}

export interface DesktopLayout {
  version: number
  revision: number
  windows: SavedWindow[]
  preferences?: DesktopPreferences
}

function context(app: RegisteredApp, snapshot?: WindowSnapshot) {
  // Published snapshots are local by default. A module must explicitly
  // select and validate the fields it can safely reopen on another device.
  try {
    if (snapshot) return app.recover?.(snapshot)
  } catch {
    // An incompatible module must not prevent other windows from opening.
  }
}

export function capture({ windows, stack }: Workspace): SavedWindow[] {
  return windows.map(({ id, app, number, mode, normal, snapshot, initialState }) => ({
    appId: app.appId, number, normal, mode, layer: stack.indexOf(id) + 1,
    context: context(app, snapshot ?? initialState),
  }))
}

export function restore(layout: DesktopLayout, apps: readonly RegisteredApp[]) {
  const workspace: Workspace = { windows: [], stack: [] }
  const layers = new Map<number, string>()
  const seen = new Set<string>()
  let incomplete = false
  if (layout.version !== 1 || !Array.isArray(layout.windows)) return { workspace, incomplete: true }
  for (const saved of layout.windows) {
    const { appId, number, normal, mode, layer } = saved
    const id = `${appId}-${number}`
    const app = apps.find(candidate => candidate.appId === appId)
    if (!app || seen.has(id)) {
      incomplete = true
      continue
    }
    const initialState = context(app, saved.context)
    if (saved.context && !initialState) incomplete = true
    seen.add(id)
    workspace.windows.push({ app, id, number, normal, mode, initialState, slot: workspace.windows.length })
    if (layer > 0) layers.set(layer, id)
  }
  workspace.stack = [...layers.keys()].sort((a, b) => a - b).map(layer => layers.get(layer)!)
  return { workspace, incomplete }
}
