import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../../../desktop/SessionToken'
import { Language } from '../../../../i18n'
import Panel from './Panel'

const current = { current: '0.0.2', previous: '0.0.1', health: 'ready' }
const preview = { target: '0.0.3', sha256: 'digest', size: 8348576, token: 'approval' }

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function show(responses: Response[], language = 'en') {
  const calls: { path: string, token: string | null, body: BodyInit | null | undefined }[] = []
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    calls.push({ path, token: new Headers(init.headers).get('X-CSRF-Token'), body: init.body })
    return responses.shift()
  })
  render(<Language value={language}><SessionToken value="bound">
    <Panel modules={{}} active="updates" select={vi.fn()} />
  </SessionToken></Language>)
  return calls
}

const choose = () => {
  const file = new File(['generated'], 'update.rmb')
  fireEvent.change(document.querySelector('input[type=file]')!, { target: { files: [file] } })
  return file
}

it('keeps file selection, approval, cancellation and restart separate', async () => {
  const calls = show([current, preview, {}, preview, { restarting: true }].map(data => Response.json(data)))
  await screen.findByText('Service ready')
  expect(screen.queryByText('Install and restart')).toBeNull()
  const file = choose()
  await screen.findByText('Signature verified')
  expect(calls[1]).toEqual({ path: '/api/v1/system/updates/review', token: 'bound', body: file })
  expect(calls.length).toBe(2)
  fireEvent.click(screen.getByText('Cancel'))
  await screen.findByText('Choose update file')
  expect(calls[2].path).toMatch(/cancel$/)
  choose()
  fireEvent.click(await screen.findByText('Install and restart'))
  await screen.findByText('Sign in again')
  expect(calls[4]).toEqual({ path: '/api/v1/system/updates/install', token: 'bound', body: JSON.stringify({ token: 'approval' }) })
})

it('reports automatic return and rejects incompatible updates in German', async () => {
  show([Response.json({ ...current, failed: '0.0.3' }), Response.json({ code: 'INCOMPATIBLE' }, { status: 409 })], 'de')
  await screen.findByText(/0.0.3 konnte nicht starten/)
  choose()
  await screen.findByText(/nicht kompatibel/)
  expect(screen.queryByText('Installieren und neu starten')).toBeNull()
})

it('shows no version or file input to an ordinary user', async () => {
  show([Response.json({ code: 'ACCESS_DENIED' }, { status: 403 })])
  await screen.findByText(/Only local administrators/)
  expect(document.querySelector('input[type=file]')).toBeNull()
  expect(screen.queryByText('Service ready')).toBeNull()
})

it('distinguishes an interrupted update from an unbootable release after local recovery', async () => {
  show([Response.json({ ...current, failed: '0.0.3', interrupted: true })])
  expect((await screen.findByRole('alert')).textContent).toContain('Update to 0.0.3 was interrupted')
  expect(screen.getByText('RunMyBox 0.0.2')).toBeTruthy()
})
