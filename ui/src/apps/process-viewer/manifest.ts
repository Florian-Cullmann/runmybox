import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './process-viewer.svg'

export default {
  appId: 'process-viewer',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  requiresSession: true,
  initialSize: { width: 452, height: 356 },
  load: () => import('./Window'),
} satisfies AppManifest
