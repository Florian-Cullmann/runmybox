import { createMessages } from '../../i18n'
import english from './locales/en.json'

export const messages = createMessages(english, import.meta.glob('./locales/*.json', {
  eager: true,
  import: 'default',
}))

export function label(template: string, name: string) {
  return template.replace('{name}', () => name)
}
