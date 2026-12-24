import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './browser.svg'

export default {
  appId: 'browser',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  initialSize: { width: 820, height: 520 },
  load: () => import('./Window'),
} satisfies AppManifest
