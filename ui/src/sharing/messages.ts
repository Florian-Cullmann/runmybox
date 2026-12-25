import { createMessages } from '../i18n'
import english from './locales/en.json'

export const messages = createMessages(english, import.meta.glob('./locales/*.json', {
  eager: true,
  import: 'default',
}))

export const sharingChanged = 'runmybox-sharing'

export interface Scope {
  path: string
  mode: 'read' | 'upload'
  expiresAt: string
}

export function expires(language: string, value: string) {
  const date = new Date(value).toLocaleString(language, { dateStyle: 'medium', timeStyle: 'medium' })
  return messages.get(language).expires.replace('{date}', date)
}
