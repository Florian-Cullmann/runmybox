import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './store.svg'

export default {
  appId: 'store',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  requiresSession: true,
  initialSize: { width: 796, height: 630 },
  load: () => import('./Window'),
} satisfies AppManifest
