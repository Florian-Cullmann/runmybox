import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import { recover } from './recovery'
import icon from './editor.svg'

export default {
  appId: 'editor',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  requiresSession: true,
  initialSize: { width: 640, height: 494 },
  recover,
  load: () => import('./Window'),
} satisfies AppManifest
