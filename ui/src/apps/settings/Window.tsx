import { useState } from 'react'
import type { SettingsModule } from './Layout'

const modules = import.meta.glob<SettingsModule>('./modules/*/module.ts', {
  eager: true,
  import: 'default',
})

export default function SettingsWindow() {
  const [active, select] = useState(Object.keys(modules)[0])
  const { Panel } = modules[active]
  return <Panel key={active} modules={modules} active={active} select={select} />
}
