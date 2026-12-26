import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { DesktopLayout } from '../../desktop/layout'
import { registry } from '../../desktop/registry'
import { AuthenticatedDesktop } from '../../session/ServerDesktop'
import { recoverWeb } from './recovery'

const clock = 'A'.repeat(26)
const reader = 'B'.repeat(26)
const worker = 'C'.repeat(26)
const normal = { left: 260, top: 84, width: 650, height: 456 }
const embedded = { appId: 'store', number: 2, normal, mode: 'normal', layer: 1,
  context: { version: 1, data: clock } } as const

beforeEach(() => {
  // Keep the frame local in happy-dom. Safari exercises real navigation.
  const create = document.createElement.bind(document)
  vi.spyOn(document, 'createElement').mockImplementation((tag, options) => {
    const node = create(tag, options)
    if (node instanceof HTMLIFrameElement) node.srcdoc = ''
    return node
  })
})

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function desktop(layout: DesktopLayout = { version: 1, revision: 0, windows: [] }, policy: boolean | null = true) {
  function item(id: string, name: string, instance: string) {
    return { id, name, access: [], web: instance !== worker,
      instance: { id: instance, state: 'running', definition: { services: { app: {} } } } }
  }
  const installed = [item('clock', 'Clock', clock), item('reader', 'Field reader', reader), item('worker', 'Worker', worker)]
  const writes: DesktopLayout[] = []
  const request = vi.fn(async (url: string, options: RequestInit) => {
    if (url === '/api/v1/session') return Response.json({ user: 'robin', csrf: 'sample', remainingMs: 1800000 })
    if ((options.headers as Record<string, string>)['X-CSRF-Token'] !== 'sample') return new Response(null, { status: 403 })
    if (url === '/api/v1/desktop/layout') {
      if (options.method !== 'PUT') return Response.json(layout)
      writes.push(JSON.parse(String(options.body)))
      return new Response(null, { status: 204 })
    }
    if (url === '/api/v1/store') return Response.json({ view: { installed, installer: true, offers: [] } })
    if (url === '/api/v1/web-apps/' + clock && policy !== null) return Response.json({ name: 'Clock', embed: policy })
    if (url === '/api/v1/web-apps/' + reader) return Response.json({ name: 'Field reader', embed: false })
    return new Response(null, { status: 403 })
  })
  vi.stubGlobal('fetch', request)
  const app = render(<AuthenticatedDesktop apps={registry.apps} />)
  return { request, writes, app, setPolicy(next: boolean | null) { policy = next } }
}

async function store() {
  fireEvent.click(await screen.findByLabelText('Open App Store'))
  fireEvent.click(await screen.findByText('Installed (3)'))
  return within(screen.getByRole('article', { name: 'Clock' }))
}

it('opens a sandboxed sibling, saves only its opaque ID and closes without a service command', async () => {
  const { writes, request } = desktop()
  const app = await store()
  fireEvent.click(await app.findByRole('button', { name: 'Open' }))
  const frame = await screen.findByTitle('Clock')
  expect(frame.getAttribute('src')).toBe('/web-apps/' + clock)
  expect(frame.getAttribute('sandbox')).toBe('')
  expect(frame.getAttribute('referrerpolicy')).toBe('no-referrer')
  const view = await screen.findByRole('region', { name: 'Clock 2' })
  expect(within(view).getByRole('link').getAttribute('rel')).toBe('noopener noreferrer')
  await waitFor(() => expect(writes.at(-1)?.windows[1]?.context).toEqual(embedded.context))
  expect(JSON.stringify(writes)).not.toMatch(/web-apps|Clock|sample/)
  fireEvent.click(screen.getByLabelText('Close Clock 2'))
  await waitFor(() => expect(writes.at(-1)?.windows).toHaveLength(1))
  expect(request.mock.calls.filter(([url]) => url === '/api/v1/store').map(([, options]) => options.method)).toEqual(['GET'])
})

it('remembers tab preference without recording a tab and offers no launch on a headless service', async () => {
  const { writes, request, app } = desktop()
  const card = await store()
  const blocked = within(screen.getByRole('article', { name: 'Field reader' }))
  expect(await blocked.findByText('This app blocks embedding.')).toBeTruthy()
  expect(blocked.getByRole('link').getAttribute('href')).toBe('/web-apps/' + reader)
  expect(blocked.queryByRole('combobox')).toBeNull()
  const headless = within(screen.getByRole('article', { name: 'Worker' }))
  expect(headless.queryByRole('link')).toBeNull()
  expect(headless.queryByRole('button')).toBeNull()
  expect(request.mock.calls.some(([url]) => url.includes(worker))).toBe(false)
  fireEvent.change(await card.findByRole('combobox'), { target: { value: 'tab' } })
  expect(card.getByRole('link').getAttribute('target')).toBe('_blank')
  expect(card.getByRole('link').getAttribute('href')).toBe('/web-apps/' + clock)
  await waitFor(() => expect(writes.at(-1)?.preferences?.webTabs).toEqual(['clock']))
  expect(writes.at(-1)?.windows).toHaveLength(1)
  app.unmount()
  desktop(writes.at(-1))
  fireEvent.click(await screen.findByText('Installed (3)'))
  const again = within(screen.getByRole('article', { name: 'Clock' }))
  expect((await again.findByRole<HTMLSelectElement>('combobox')).value).toBe('tab')
  expect(document.querySelector('iframe')).toBeNull()
  fireEvent.change(again.getByRole('combobox'), { target: { value: 'window' } })
  expect(again.getByRole('button', { name: 'Open' })).toBeTruthy()
})

it('restores bounds on a smaller desktop and checks fresh framing and access before navigating', async () => {
  vi.stubGlobal('innerWidth', 800)
  vi.stubGlobal('innerHeight', 700)
  const saved = { version: 1, revision: 4, windows: [embedded] }
  const { app, writes } = desktop(saved)
  await screen.findByTitle('Clock')
  const view = await screen.findByRole('region', { name: 'Clock 2' })
  expect([view.style.left, view.style.top, view.style.width, view.style.height]).toEqual(['150px', '84px', '650px', '456px'])
  expect(writes).toEqual([])
  app.unmount()
  const changed = desktop(saved, false)
  expect(await screen.findByText('This app blocks embedding.')).toBeTruthy()
  expect(screen.getByRole('link').getAttribute('href')).toBe('/web-apps/' + clock)
  expect(document.querySelector('iframe')).toBeNull()
  changed.app.unmount()
  desktop(saved, null)
  expect(await screen.findByText(/Web interface unavailable/)).toBeTruthy()
  expect(screen.queryByRole('link')).toBeNull()
  expect(document.querySelector('iframe')).toBeNull()
})

it('rechecks a failed policy lookup on refresh without launching an unverified interface', async () => {
  const { setPolicy } = desktop(undefined, null)
  const card = await store()
  await card.findByRole('alert')
  expect(card.queryByRole('link')).toBeNull()
  expect(card.queryByRole('combobox')).toBeNull()
  setPolicy(true)
  fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
  expect(await card.findByRole('combobox')).toBeTruthy()
})

it('rejects URLs, app data and unsupported versions in recovery', () => {
  expect(recoverWeb({ version: 1, data: 'https://example.invalid' })).toBeUndefined()
  expect(recoverWeb({ version: 1, data: { id: clock, draft: 'private' } })).toBeUndefined()
  expect(recoverWeb({ version: 2, data: clock })).toBeUndefined()
})
