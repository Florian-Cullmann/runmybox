import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import Store from './Window'

const clock = {
  id: 'clock', name: 'Clock', key: 'bound-clock', version: '1.4.2', revision: '3', identity: '61001:61001',
  image: 'registry.example.invalid/clock@sha256:abc', digest: 'sha256:000', interval: '1', access: [],
}
const reader = {
  ...clock, id: 'reader', name: 'Field reader', key: 'bound-reader', interval: 'required',
  access: [{ folder: 'field-notes', destination: '/data/field-notes', mode: 'read-only', purpose: 'Read the field note' }],
}
const view = { installer: true, admin: true, offers: [clock, reader], installed: [] }
const instance = {
  id: 'isolated', owner: 'robin', state: 'running', folder: '', definition: { services: { app: { image: 'sha256:local' } } },
}
const installation = { ...reader, interval: '5', instance: { ...instance, folder: 'field-notes' } }
const review = { installation, token: 'once', withdraw: false }

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function show(language: string, ...responses: Response[]) {
  const request = vi.fn<typeof fetch>()
  for (const response of responses) request.mockResolvedValueOnce(response)
  vi.stubGlobal('fetch', request)
  const app = render(<Language value={language}><SessionToken value="bound"><Store /></SessionToken></Language>)
  return { request, app, body: (n: number) => JSON.parse(String(request.mock.calls[n][1]?.body)) }
}

async function click(name: string) {
  fireEvent.click(await screen.findByRole('button', { name }))
}

it('installs an eligible package in one action and shows the actual installed revision and image', async () => {
  const { request, body, app } = show('en', Response.json({ view }),
    Response.json({ view: { ...view, installed: [{ ...clock, instance }] } }))
  await click('Install')
  await screen.findByText('Running')
  expect(screen.getByText('1.4.2 · r3')).toBeTruthy()
  expect(screen.getByText('sha256:local')).toBeTruthy()
  expect(request.mock.calls[1][0]).toBe('/api/v1/store')
  expect(request.mock.calls[1][1]?.headers).toMatchObject({ 'X-CSRF-Token': 'bound' })
  expect(body(1)).toEqual({ action: 'install', package: 'clock', offer: 'bound-clock' })
  app.unmount()
  expect(request).toHaveBeenCalledTimes(2)
})

it('asks for an interval and separate access approval with no grant on cancel', async () => {
  const { request, body } = show('en', Response.json({ view }), Response.json({ review }), Response.json({ view }))
  const button = await screen.findByRole<HTMLButtonElement>('button', { name: 'Review access' })
  expect(button.disabled).toBe(true)
  fireEvent.change(screen.getByLabelText('Interval'), { target: { value: '5' } })
  fireEvent.click(button)
  await screen.findByText('After approval')
  expect(screen.getByText('/data/field-notes')).toBeTruthy()
  expect(screen.getByText('Current access')).toBeTruthy()
  expect(request).toHaveBeenCalledTimes(2)
  expect(body(1)).toEqual({ action: 'review', package: 'reader', offer: 'bound-reader', interval: '5' })
  await click('Cancel')
  await screen.findByText('Clock')
  expect(body(2)).toEqual({ action: 'cancel', token: 'once' })
})

it('confirms the bound review and offers withdrawal for the running reader', async () => {
  const { body } = show('de', Response.json({ view }), Response.json({ review }),
    Response.json({ view: { ...view, installed: [installation] } }),
    Response.json({ review: { ...review, withdraw: true, token: 'withdraw' } }))
  fireEvent.change(await screen.findByLabelText('Intervall'), { target: { value: '5' } })
  await click('Zugriff prüfen')
  await click('Lesezugriff erlauben und installieren')
  await screen.findByText('Läuft')
  expect(body(2)).toEqual({ action: 'confirm', token: 'once' })
  await click('Zugriff entziehen')
  await screen.findByText(/Der Entzug stoppt/)
  expect(body(3)).toEqual({ action: 'withdraw', package: instance.id })
})

it('explains unavailable local artifacts, conflicts and stale metadata before any action', async () => {
  const offers = [
    { ...clock, block: 'MANIFEST_UNAVAILABLE' },
    { ...reader, port: 18080, block: 'PORT_BUSY' },
  ]
  show('en', Response.json({ view: { ...view, stale: true, offers } }))
  expect((await screen.findByRole('alert')).textContent).toContain('Catalog expired')
  const app = within(screen.getByRole('article', { name: 'Clock' }))
  expect(app.getByText(/Image manifest missing/)).toBeTruthy()
  expect(screen.getByText(/Port in use/)).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Install' })).toBeNull()
  expect(screen.queryByRole('button', { name: 'Review access' })).toBeNull()
})

it('never offers an installation without rights or retries an uncertain write', async () => {
  const { request } = show('en', Response.json({ view }), Response.json({ code: 'internal details' }, { status: 503 }),
    Response.json({ view: { ...view, installer: false, admin: false, offers: [] } }))
  await click('Install')
  expect((await screen.findByRole('alert')).textContent).toContain('Refresh before retrying')
  expect(screen.queryByText('internal details')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Install' })).toBeNull()
  await click('Refresh')
  await screen.findByText(/Ask an administrator for installation rights/)
  expect(screen.queryByRole('button', { name: 'Install' })).toBeNull()
  expect(request.mock.calls.map(([, options]) => options?.method)).toEqual(['GET', 'POST', 'GET'])
})

it('separates a changed catalog request from the running revision and its grant', async () => {
  const update = { ...reader, revision: '4', block: 'OTHER_REVISION', accessChanged: true,
    access: [{ ...reader.access[0], mode: 'read-write' }] }
  show('en', Response.json({ view: { ...view, offers: [update], installed: [installation] } }))
  await screen.findByText('The requested access has changed.')
  expect(screen.getByText('1.4.2 · r4')).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Review access' })).toBeNull()
  await click('Installed (1)')
  expect(screen.getByText('1.4.2 · r3')).toBeTruthy()
  expect(screen.getByText(/Read only/)).toBeTruthy()
  expect(screen.queryByText(/Read and write/)).toBeNull()
})
