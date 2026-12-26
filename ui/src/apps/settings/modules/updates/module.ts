import type { SettingsModule } from '../../Layout'
import { messages } from './messages'
import Panel from './Panel'

export default {
  title: language => messages.get(language).title,
  keywords: language => messages.get(language).keywords,
  icon: 'M12 3v12m-5-5 5 5 5-5M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4',
  Panel,
} satisfies SettingsModule
