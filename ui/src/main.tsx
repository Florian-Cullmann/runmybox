import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { ServerDesktop } from './session/ServerDesktop'
import { Preview } from './Preview'
import { registry } from './desktop/registry'

createRoot(document.getElementById('root')!, {
  // The window boundary reports a safe error. Never log the original exception here.
  onCaughtError: () => {},
}).render(
  <StrictMode>
    {import.meta.env.DEV
      ? <Preview apps={registry.apps.filter(app => !app.requiresSession)} simulateDenied={new URLSearchParams(location.search).get('example') === 'denied'} />
      : <ServerDesktop apps={registry.apps} />}
  </StrictMode>,
)
