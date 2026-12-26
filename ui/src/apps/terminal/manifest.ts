import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './terminal.svg'

export default {
  appId: 'terminal',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  requiresSession: true,
  initialSize: { width: 648, height: 425 },
  load: () => import('./Window'),
} satisfies AppManifest
