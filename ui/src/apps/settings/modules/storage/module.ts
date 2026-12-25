import type { SettingsModule } from '../../Layout'
import { messages } from './messages'
import Panel from './Panel'

export default {
  title: language => messages.get(language).title,
  keywords: language => messages.get(language).keywords,
  icon: 'M3 13l3-9h12l3 9M3 13h18v7H3zM6 16.5h1m3 0h1',
  Panel,
} satisfies SettingsModule
