import { createContext } from 'react'

export const Language = createContext('en')

function placeholders(text: string) {
  return (text.match(/\{[^{}]+\}/g) ?? []).sort().join()
}

// Build each module's dictionaries once. Only English keys participate in lookup.
export function createMessages<T extends Record<string, string>>(
  english: T,
  files: Record<string, unknown>,
) {
  const packs = new Map<string, T>([['en', english]])
  for (const [path, pack] of Object.entries(files)) {
    const language = path.match(/^\.\/locales\/([^/]+)\.json$/)?.[1]
    if (!language || language === 'en' || !pack || typeof pack !== 'object') continue

    const translated: Record<string, string> = {}
    for (const [key, source] of Object.entries(english)) {
      const value = (pack as Record<string, unknown>)[key]
      if (typeof value === 'string' && value.trim() && placeholders(value) === placeholders(source)) {
        translated[key] = value
      }
    }
    packs.set(language, { ...english, ...translated })
  }

  return {
    languages: [...packs.keys()],
    get: (language: string) => packs.get(language) ?? english,
  }
}
