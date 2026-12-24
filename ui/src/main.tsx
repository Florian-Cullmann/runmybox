import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Preview } from './Preview'
import { registry } from './desktop/registry'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Preview apps={registry.apps} />
  </StrictMode>,
)
