import type { AppManifest } from '../../desktop/app'
import { messages } from './messages'
import icon from './notes.svg'

export default {
  appId: 'notes',
  nameKey: 'name',
  englishName: messages.get('en').name,
  localizedName: language => messages.get(language).name,
  icon,
  fromText: text => ({ version: 1, data: text }),
  load: () => import('./Window'),
} satisfies AppManifest
