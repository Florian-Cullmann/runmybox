import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Guest, takeGuestLink } from './sharing/Guest'
import { ServerDesktop } from './session/ServerDesktop'
import { Preview } from './Preview'
import { registry } from './desktop/registry'

const guest = !import.meta.env.DEV && location.pathname === '/guest'
const link = guest ? takeGuestLink() : undefined

createRoot(document.getElementById('root')!, {
  // The window boundary reports a safe error. Never log the original exception here.
  onCaughtError: () => {},
}).render(
  <StrictMode>
    {import.meta.env.DEV
      ? <Preview apps={registry.apps.filter(app => !app.requiresSession)} simulateDenied={new URLSearchParams(location.search).get('example') === 'denied'} />
      : guest ? <Guest link={link} /> : <ServerDesktop apps={registry.apps} />}
  </StrictMode>,
)
