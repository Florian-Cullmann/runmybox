import { lazy, type ComponentType } from 'react'
import type { AppManifest, AppWindowProps } from './app'

export type RegisteredApp = Omit<AppManifest, 'load'> & {
  Window: ComponentType<AppWindowProps>
}

export function appName(app: RegisteredApp, language: string) {
  return app.localizedName?.(language) || app.englishName
}

export function matchingApps(apps: readonly RegisteredApp[], language: string, query: string) {
  const term = query.trim().toLocaleLowerCase(language)
  return apps.filter(app => [appName(app, language), app.englishName]
    .some(name => name.toLocaleLowerCase(language).includes(term)))
}

function isManifest(value: unknown): value is AppManifest {
  if (!value || typeof value !== 'object') return false
  const { appId, nameKey, englishName, localizedName, icon, fromText, recover, initialSize, load, requiresSession } = value as Partial<AppManifest>
  if (typeof appId !== 'string' || !/^[a-z][a-z0-9-]{0,63}$/.test(appId)) return false
  if (requiresSession !== undefined && typeof requiresSession !== 'boolean') return false
  if (recover !== undefined && typeof recover !== 'function') return false
  if (fromText !== undefined && typeof fromText !== 'function') return false
  if (initialSize !== undefined && ![initialSize?.width, initialSize?.height].every(n => Number.isFinite(n) && n > 0)) return false
  return [nameKey, englishName, icon].every(
    field => typeof field === 'string' && field.trim() !== '' && field === field.trim(),
  ) && typeof load === 'function' && (localizedName === undefined || typeof localizedName === 'function')
}

export function createRegistry(entries: Record<string, unknown>) {
  const apps: RegisteredApp[] = []
  const errors: string[] = []
  const paths = new Map<string, string[]>()

  // Collect every claim before registering anything. A duplicate has no winner.
  for (const [path, entry] of Object.entries(entries)) {
    const id = (entry as Partial<AppManifest> | null)?.appId
    if (typeof id !== 'string' || !id.trim()) {
      errors.push(`Missing app ID at ${path}`)
      continue
    }
    const sources = paths.get(id) ?? []
    sources.push(path)
    paths.set(id, sources)
  }
  for (const [id, sources] of paths) {
    if (sources.length > 1) {
      errors.push(`Duplicate app ID "${id}" in ${sources.join(', ')}`)
      continue
    }
    const entry = entries[sources[0]]
    if (!isManifest(entry)) {
      errors.push(`Invalid app manifest at ${sources[0]}`)
      continue
    }
    const { appId, nameKey, englishName, localizedName, icon, fromText, recover, initialSize, load, requiresSession } = entry
    apps.push({ appId, nameKey, englishName, localizedName, icon, fromText, recover, initialSize, requiresSession, Window: lazy(load) })
  }
  return { apps, errors }
}

export const registry = createRegistry(import.meta.glob('../apps/*/manifest.ts', {
  eager: true,
  import: 'default',
}))

if (import.meta.env.DEV) {
  for (const error of registry.errors) console.error(error)
}
