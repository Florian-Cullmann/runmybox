import type { SettingsModule } from '../../Layout'
import { messages } from './messages'
import Panel from './Panel'

export default {
  title: language => messages.get(language).title,
  keywords: language => messages.get(language).keywords,
  icon: 'M3 11a9 9 0 1 1 2.5 7M3 5v6h6M12 7v5l3 2',
  Panel,
} satisfies SettingsModule
