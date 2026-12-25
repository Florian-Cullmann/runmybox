import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './containers.svg'

export default {
  appId: 'containers',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  requiresSession: true,
  initialSize: { width: 842, height: 614 },
  load: () => import('./Window'),
} satisfies AppManifest
