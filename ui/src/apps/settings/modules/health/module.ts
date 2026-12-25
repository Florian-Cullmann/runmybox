import type { SettingsModule } from '../../Layout'
import { messages } from './messages'
import Panel from './Panel'

export default {
  title: language => messages.get(language).title,
  keywords: language => messages.get(language).keywords,
  icon: 'M2 12h5l3-8 4 16 3-8h5',
  Panel,
} satisfies SettingsModule
