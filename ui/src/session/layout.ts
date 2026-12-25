import { capture, restore, type DesktopLayout } from '../desktop/layout'
import type { RegisteredApp } from '../desktop/registry'
import type { Workspace } from '../desktop/windows'

const endpoint = '/api/v1/desktop/layout'
export type LayoutIssue = 'layoutIncomplete' | 'layoutChanged' | 'layoutFailed'

export async function loadLayout(
  apps: readonly RegisteredApp[], csrf: string, lifetime: AbortSignal,
  report: (issue: LayoutIssue) => void, revoke: () => void,
) {
  const headers = { 'X-CSRF-Token': csrf }
  const signal = () => AbortSignal.any([lifetime, AbortSignal.timeout(10000)])
  const response = await fetch(endpoint, { headers, signal: signal() })
  if (!lifetime.aborted && response.status === 401) revoke()
  if (!response.ok) throw new Error()
  const layout: DesktopLayout = await response.json()
  const { workspace, incomplete } = restore(layout, apps)
  let blocked = incomplete
  if (incomplete && !lifetime.aborted) report('layoutIncomplete')

  // Only one write in flight. Coalesce newer changes and never replay a
  // stale or uncertain write against another revision or session.
  let revision = layout.revision
  let latest = capture(workspace)
  let encoded = JSON.stringify(latest)
  let pending: Promise<void> | undefined
  async function write() {
    try {
      while (!lifetime.aborted) {
        const windows = latest
        const result = await fetch(endpoint, {
          method: 'PUT', headers: { ...headers, 'Content-Type': 'application/json' },
          body: JSON.stringify({ version: 1, revision, windows }),
          keepalive: true, signal: signal(),
        })
        if (lifetime.aborted) return
        if (!result.ok) {
          blocked = true
          if (result.status === 401 || result.status === 403) revoke()
          else report(result.status === 409 ? 'layoutChanged' : 'layoutFailed')
          return
        }
        revision++
        if (windows === latest) return
      }
    } catch {
      blocked = true
      if (!lifetime.aborted) report('layoutFailed')
    } finally {
      pending = undefined
    }
  }

  return {
    workspace,
    save(state: Workspace) {
      if (blocked || lifetime.aborted) return
      const windows = capture(state)
      const next = JSON.stringify(windows)
      if (next === encoded) return
      latest = windows
      encoded = next
      pending ??= write()
    },
    flush: () => pending,
  }
}

export type LayoutSession = Awaited<ReturnType<typeof loadLayout>>
