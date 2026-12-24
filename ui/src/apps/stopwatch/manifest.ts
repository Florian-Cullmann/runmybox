import type { AppManifest } from '../../desktop/app'
import strings from './locales/en.json'
import icon from './stopwatch.svg'

export default {
  appId: 'stopwatch',
  nameKey: 'name',
  englishName: strings.name,
  icon,
  load: () => import('./Window'),
} satisfies AppManifest
