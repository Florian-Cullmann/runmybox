import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './settings.svg'

export default {
  appId: 'settings',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  requiresSession: true,
  initialSize: { width: 884, height: 538 },
  load: () => import('./Window'),
} satisfies AppManifest
