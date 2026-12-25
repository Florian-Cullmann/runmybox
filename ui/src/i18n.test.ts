import { expect, it } from 'vitest'
import { createMessages } from './i18n'

it('resolves a partial pack per module and key, including missing locales and invalid values', () => {
  const english = { name: 'Files', open: 'Open {name}', save: 'Save', close: 'Close', exit: 'Exit' }
  const translations = createMessages(english, {
    './locales/de.json': { name: 'Dateien', open: 'Öffnen {file}', save: '   ', exit: false, extra: 'Unused' },
  })
  const other = createMessages({ name: 'Notes' }, {})
  expect(translations.get('de')).toEqual({ ...english, name: 'Dateien' })
  expect(translations.get('fr')).toEqual(english)
  expect(other.get('de').name).toBe('Notes')
  expect(translations.get('en')).toEqual(english)
})

// Review each contributed file against the English in its own folder. Gaps are allowed.
const files = import.meta.glob<Record<string, string>>('./{desktop,session,sharing,apps/*,apps/settings/modules/*}/locales/*.json', {
  import: 'default',
  eager: true,
})

it.each(Object.keys(files))('validates keys, nonempty text and placeholders in %s', path => {
  const pack = files[path]
  const english = files[path.replace(/[^/]+\.json$/, 'en.json')]
  const resolved = createMessages(english, { './locales/test.json': pack }).get('test')
  if (path.startsWith('./desktop/')) expect(pack.languageName?.trim()).toBeTruthy()
  for (const [key, value] of Object.entries(pack)) {
    expect(typeof value, key).toBe('string')
    expect(value.trim(), key).toBeTruthy()
    expect(resolved[key], key).toBe(value)
  }
})
