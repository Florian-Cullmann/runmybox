import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { messages } from './messages'
import { SessionToken } from './SessionToken'

const resources = ['space', 'drive', 'service', 'backup'] as const
const poolWithUpdates = [...resources, 'update'] as const
const bootResources = ['space', 'service', 'update'] as const
const levels = ['ok', 'unmonitored', 'unknown', 'warning', 'critical', 'recovered'] as const
const sources = ['simulation', 'pool', 'folders', 'boot'] as const

export interface HealthCheck {
  resource: typeof resources[number] | typeof bootResources[number]
  level: typeof levels[number]
  id?: number
  changed?: number
  acknowledged?: boolean
  stale?: boolean
}

export interface HealthView {
  source: typeof sources[number]
  used?: number
  checks: HealthCheck[]
}

export type HealthNotice = Pick<HealthCheck, 'resource' | 'level'> & Pick<HealthView, 'source'>

export function resourceName(language: string, { source, resource }: HealthNotice) {
  const t = messages.get(language)
  switch (resource) {
    case 'space': return source === 'boot' ? t.bootVolume : source === 'folders' ? t.folderVolume : t.testPool
    case 'drive': return source === 'simulation' ? t.testDrive : t.poolDrives
    case 'service': return source === 'folders' ? t.folderCheck : t.storageService
    case 'update': return t.systemUpdate
    case 'backup': return t.backupJob
  }
}

export function healthGuidance(language: string, { resource, level, source }: HealthNotice) {
  const t = messages.get(language)
  if (level === 'recovered') return t.healthRecovered
  switch (resource) {
    case 'space':
      if (source === 'boot') return t.bootSpace
      return level === 'warning' ? t.spaceWarning : t.spaceCritical
    case 'update': return t.updateFailure
    case 'drive': return t.driveFailure
    case 'service': return source === 'folders' ? t.folderFailure : t.serviceFailure
    case 'backup': return t.backupFailure
  }
}

// Rebuild the fixed schema. Never retain or display response text, paths or names.
function readView(data: HealthView): HealthView {
  const { source, checks, used } = data
  if (!sources.includes(source) || !Array.isArray(checks)) throw new Error()
  const expected = source === 'boot' ? bootResources
    : source === 'pool' && checks.length === poolWithUpdates.length ? poolWithUpdates : resources
  if (checks.length !== expected.length ||
      (used !== undefined && (!Number.isInteger(used) || used < 0 || used > 100))) throw new Error()
  return { source, used, checks: checks.map(({ resource, level, id, changed, acknowledged, stale }, index) => {
    if (resource !== expected[index] || !levels.includes(level)) throw new Error()
    if (level === 'warning' || level === 'critical' || level === 'recovered') {
      if (!id || !Number.isSafeInteger(id) || id < 1 || !Number.isSafeInteger(changed) ||
          !changed || Number.isNaN(new Date(changed).valueOf())) throw new Error()
      return { resource, level, id, changed, acknowledged: acknowledged === true, stale: stale === true }
    }
    return { resource, level }
  }) }
}

type Failure = 'denied' | 'changed' | 'unavailable'

// Share one polling loop and one current reading across all Settings windows.
// Only an explicit user action can send a POST. Polling never renews a session.
export function useHealth(enabled = false) {
  const token = useContext(SessionToken)
  const [view, setView] = useState<HealthView>()
  const [error, setError] = useState<Failure>()
  const [busy, setBusy] = useState(false)
  const active = useRef<AbortController | null>(null)

  const update = useCallback(async (acknowledge?: number) => {
    if (!token || !enabled) return
    if (active.current) {
      if (!acknowledge) return
      active.current.abort()
    }
    const controller = new AbortController()
    active.current = controller
    if (acknowledge) setBusy(true)
    try {
      const result = await fetch('/api/v1/health', {
        method: acknowledge ? 'POST' : 'GET', cache: 'no-store', redirect: 'error',
        headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]),
        body: acknowledge ? JSON.stringify({ acknowledge }) : undefined,
      })
      if (controller.signal.aborted) return
      if (result.status === 401 || result.status === 403) {
        setView(undefined)
        setError('denied')
      } else if (result.status === 409) {
        setError('changed')
      } else {
        if (!result.ok) throw new Error()
        const next = readView(await result.json())
        if (controller.signal.aborted) return
        setView(previous => JSON.stringify(previous) === JSON.stringify(next) ? previous : next)
        setError(undefined)
      }
    } catch {
      if (!controller.signal.aborted) setError('unavailable')
    } finally {
      if (!controller.signal.aborted) {
        active.current = null
        if (acknowledge) setBusy(false)
      }
    }
  }, [enabled, token])

  const denied = !enabled || !token || error === 'denied'
  useEffect(() => {
    if (denied) return
    void update()
    const timer = window.setInterval(() => { void update() }, 3000)
    return () => {
      active.current?.abort()
      active.current = null
      window.clearInterval(timer)
    }
  }, [denied, update])

  return { view: denied ? undefined : view, error: denied ? 'denied' as const : error, busy,
    refresh: () => { void update() }, acknowledge: (id: number) => { void update(id) } }
}

export const Health = createContext<ReturnType<typeof useHealth> | null>(null)
