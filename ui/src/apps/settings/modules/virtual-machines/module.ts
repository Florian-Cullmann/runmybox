import type { SettingsModule } from '../../Layout'
import { messages } from './messages'
import Panel from './Panel'

export default {
  title: language => messages.get(language).title,
  keywords: language => messages.get(language).keywords,
  icon: 'M3 4h18v13H3z M9 21h6 M12 17v4 M7 9l2 2-2 2 M12 13h4',
  Panel,
} satisfies SettingsModule
