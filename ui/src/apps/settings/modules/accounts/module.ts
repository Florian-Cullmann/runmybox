import type { SettingsModule } from '../../Layout'
import { messages } from './messages'
import Panel from './Panel'

export default {
  title: language => messages.get(language).category,
  icon: 'M15 20v-1a6 5 0 0 0-12 0v1M9 4a3.5 3.5 0 1 0 .1 0M16 5a3 3 0 0 1 0 6m1 3q5 1 5 6',
  Panel,
} satisfies SettingsModule
