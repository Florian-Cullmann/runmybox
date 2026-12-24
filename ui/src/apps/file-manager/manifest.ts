import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './folder.svg'

export default {
  appId: 'file-manager',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  initialSize: { width: 842, height: 472 },
  load: () => import('./Window'),
} satisfies AppManifest
