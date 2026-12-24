import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './access.svg'

export default {
  appId: 'access',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  requiresSession: true,
  initialSize: { width: 786, height: 470 },
  load: () => import('./Window'),
} satisfies AppManifest
