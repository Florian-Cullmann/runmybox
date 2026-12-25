import type { SettingsModule } from '../../Layout'
import { messages } from './messages'
import Panel from './Panel'

export default {
  title: language => messages.get(language).category,
  keywords: language => messages.get(language).keywords,
  icon: 'M12 3a9 9 0 1 0 0 18h1a2 2 0 0 0 1-3.7 2 2 0 0 1 1-3.7h2.5C23 13.6 22 3 12 3ZM7 11h.2M10 7.5h.2M15 7.5h.2M6.9 15h.2',
  Panel,
} satisfies SettingsModule
