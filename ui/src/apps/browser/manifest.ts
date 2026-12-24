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
  recover({ version, data }) {
    // Only bundled examples can reopen without visiting an external address.
    if (version === 1 && (data === 'guide' || data === 'list')) return { version, data }
  },
  load: () => import('./Window'),
} satisfies AppManifest
