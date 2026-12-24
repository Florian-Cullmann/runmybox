import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Preview } from './Preview'
import { registry } from './desktop/registry'

createRoot(document.getElementById('root')!, {
  // The window boundary reports a safe error. Never log the original exception here.
  onCaughtError: () => {},
}).render(
  <StrictMode>
    <Preview apps={registry.apps}
      simulateDenied={import.meta.env.DEV && new URLSearchParams(location.search).get('example') === 'denied'} />
  </StrictMode>,
)
