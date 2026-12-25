import type { SettingsModule } from '../../Layout'
import { messages } from '../../../../sharing/messages'
import Panel from './Panel'

export default {
  title: language => messages.get(language).title,
  keywords: language => messages.get(language).policy,
  icon: 'M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-2 2m3 6a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l2-2',
  Panel,
} satisfies SettingsModule
