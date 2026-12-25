import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import { recover } from './recovery'
import icon from './stopwatch.svg'

export default {
  appId: 'stopwatch',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  recover,
  load: () => import('./Window'),
} satisfies AppManifest
