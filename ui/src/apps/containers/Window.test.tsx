import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import Containers from './Window'

const sample = 'sha256:' + 'b'.repeat(64)
const app = { image: sample, platform: 'linux/arm64', environment: { INTERVAL_SECONDS: '5' } }
const definition = { services: { app } }
const view = { admin: true, installer: true, sample, instances: [] }
const instance = { definition, revision: 'sha256:' + 'a'.repeat(64), owner: 'robin', uid: 61001, id: 'guest', state: 'stopped' }

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function show(language: string, ...responses: Response[]) {
  const request = vi.fn<typeof fetch>()
  for (const response of responses) request.mockResolvedValueOnce(response)
  vi.stubGlobal('fetch', request)
  const window = render(<Language value={language}><SessionToken value="bound"><Containers /></SessionToken></Language>)
  return {
    request, window,
    body: (index: number) => JSON.parse(String(request.mock.calls[index][1]?.body)),
  }
}

async function click(name: string) {
  fireEvent.click(await screen.findByRole('button', { name }))
}

it('round trips the guided settings through server validation and explicitly confirms the exact version', async () => {
  const { request, body, window } = show('en', Response.json({ view }), Response.json({ definition }),
    Response.json({ review: { action: 'install', token: 'once', instance } }),
    Response.json({ view: { ...view, instances: [instance] } }))
  fireEvent.change(await screen.findByLabelText('Sample interval'), { target: { value: '5' } })
  await click('Compose JSON')
  const editor = screen.getByRole<HTMLTextAreaElement>('textbox')
  expect(JSON.parse(editor.value)).toEqual(definition)
  await click('Guided setup')
  expect(body(1)).toEqual({ action: 'validate', definition: editor.value })
  expect((await screen.findByLabelText<HTMLSelectElement>('Sample interval')).value).toBe('5')
  await click('Review installation')
  expect(JSON.parse(body(2).definition)).toEqual(definition)
  await screen.findByText(instance.revision)
  expect(request).toHaveBeenCalledTimes(3)
  await click('Install this version')
  expect(body(3)).toEqual({ action: 'confirm', token: 'once' })
  expect(request.mock.calls[3][1]?.headers).toMatchObject({ 'X-CSRF-Token': 'bound' })
  await screen.findByText('Stopped')
  window.unmount()
  expect(request).toHaveBeenCalledTimes(4)
})

it('preserves disallowed text instead of silently removing the mount on a mode switch', async () => {
  const { body } = show('de', Response.json({ view }), Response.json({ code: 'INVALID_DEFINITION' }, { status: 400 }))
  await click('Compose-JSON')
  const source = JSON.stringify({ services: { app: { ...app, volumes: ['/:/data'] } } })
  fireEvent.change(screen.getByRole('textbox'), { target: { value: source } })
  await click('Geführte Einrichtung')
  expect((await screen.findByRole('alert')).textContent).toContain('Definition nicht unterstützt')
  expect(body(1).definition).toEqual(source)
  expect(screen.getByRole<HTMLTextAreaElement>('textbox').value).toBe(source)
})

it('shows only authorized actions and no installation controls after denial', async () => {
  show('en', Response.json({ view: { admin: false, installer: false, instances: [] } }))
  await screen.findByText(/need installation rights/)
  expect(screen.queryByText('Installers')).toBeNull()
  expect(screen.queryByText('New container')).toBeNull()
})

it('requires a separate administrator decision and allows cancellation without a start', async () => {
  const existing = { ...view, instances: [instance] }
  const { body, request } = show('en', Response.json({ view: existing }),
    Response.json({ review: { action: 'grant', token: 'grant', instance } }), Response.json({ view: existing }))
  await click('Allow field notes')
  expect(body(1)).toEqual({ action: 'grant', target: 'guest', folder: 'field-notes' })
  await screen.findByText(/read the managed Field notes/)
  await click('Cancel')
  await screen.findByText('Stopped')
  expect(body(2)).toEqual({ action: 'cancel', token: 'grant' })
  expect(request).toHaveBeenCalledTimes(3)
})

it('passes the longest catalog reference intact and limits guided input to 327 characters', async () => {
  const { body } = show('en', Response.json({ view }), Response.json({ code: 'IMAGE_UNAVAILABLE' }, { status: 409 }))
  const field = await screen.findByLabelText<HTMLInputElement>('Image ID or pinned repository')
  const image = 'registry.example.invalid/'.padEnd(255, 'x') + '@' + sample
  expect(field.maxLength).toBe(image.length)
  fireEvent.change(field, { target: { value: image } })
  await click('Review installation')
  expect(JSON.parse(body(1).definition).services.app.image).toBe(image)
  await screen.findByRole('alert')
})
