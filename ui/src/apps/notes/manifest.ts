import type { AppManifest } from '../../desktop/app'
import strings from './locales/en.json'
import icon from './notes.svg'

export default {
  appId: 'notes',
  nameKey: 'name',
  englishName: strings.name,
  icon,
  load: () => import('./Window'),
} satisfies AppManifest
