import { expect, it, vi } from 'vitest'
import { createRegistry, registry } from './registry'

const manifest = {
  appId: 'sample',
  nameKey: 'name',
  englishName: 'Sample',
  icon: 'icon.svg',
  load: vi.fn(),
}

it('validates every discovered manifest without loading a window', () => {
  expect(registry.errors).toEqual([])
  const { apps } = createRegistry({ './sample/manifest.ts': manifest })
  expect(apps.map(app => app.appId)).toEqual(['sample'])
  expect(manifest.load).not.toHaveBeenCalled()
})

it('keeps session-dependent tools out of the unauthenticated preview', () => {
  const { apps, errors } = createRegistry({
    tool: { ...manifest, requiresSession: true },
    invalid: { ...manifest, appId: 'invalid', requiresSession: 'yes' },
  })
  expect(apps[0].requiresSession).toBe(true)
  expect(errors).toEqual(['Invalid app manifest at invalid'])
  expect(registry.apps.find(app => app.appId === 'settings')?.requiresSession).toBe(true)
})

it('rejects IDs that cannot round-trip in a layout and invalid recovery hooks', () => {
  const { apps, errors } = createRegistry({
    invalid: { ...manifest, appId: 'private/path' },
    badHook: { ...manifest, recover: true },
  })
  expect(apps).toHaveLength(0)
  expect(errors).toHaveLength(2)
})

it.each(['appId', 'nameKey', 'icon', 'englishName', 'load'])('reports a missing %s with its path', field => {
  const { apps, errors } = createRegistry({ 'missing/manifest.ts': { ...manifest, [field]: '' } })
  expect(apps).toHaveLength(0)
  expect(errors[0]).toContain('missing/manifest.ts')
})

it('rejects every duplicate even when the last descriptor is malformed', () => {
  const entries = {
    'one/manifest.ts': manifest,
    'two/manifest.ts': { ...manifest, englishName: 'Another' },
    'three/manifest.ts': { ...manifest, icon: '' },
    'other/manifest.ts': { ...manifest, appId: 'other' },
  }
  for (const order of [entries, Object.fromEntries(Object.entries(entries).reverse())]) {
    const { apps, errors } = createRegistry(order)
    expect(apps.map(app => app.appId)).toEqual(['other'])
    const error = errors.find(message => message.includes('Duplicate'))
    for (const path of ['one/', 'two/', 'three/']) expect(error).toContain(path)
  }
})
