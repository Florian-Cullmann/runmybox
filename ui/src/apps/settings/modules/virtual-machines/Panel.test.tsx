import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Language } from '../../../../i18n'
import { SessionToken } from '../../../../desktop/SessionToken'
import Panel from './Panel'
import module from './module'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function open(token: string | null = 'csrf', lang = 'en') {
  return render(<Language.Provider value={lang}>
    <SessionToken.Provider value={token}>
      <Panel active="vm" select={vi.fn()} modules={{ vm: module }} />
    </SessionToken.Provider>
  </Language.Provider>)
}

const id = 'A'.repeat(26)
const disk = { id, network: 'off', state: 'stopped' }
const button = (name: string) => screen.findByRole('button', { name })

it('keeps test controls out of the local preview', () => {
  const request = vi.fn()
  vi.stubGlobal('fetch', request)
  open(null)
  expect(screen.getByRole('alert').textContent).toContain('isolated test')
  expect(request).not.toHaveBeenCalled()
  expect(screen.queryByRole('combobox')).toBeNull()
})

it('creates an offline VM, uses the returned identity and checks the guest file', async () => {
  const steps = [{ state: 'empty' }, disk, { ...disk, state: 'running', digest: 'c'.repeat(64), retained: true }, disk]
  const calls: unknown[] = []
  vi.stubGlobal('fetch', async (url: string, opt: RequestInit) => {
    expect(url).toBe('/api/v1/vm')
    expect(new Headers(opt.headers).get('X-CSRF-Token')).toBe('csrf')
    if (opt.method === 'POST') calls.push(JSON.parse(String(opt.body)))
    return Response.json(steps.shift())
  })
  open()
  expect((await screen.findByRole<HTMLSelectElement>('combobox')).value).toBe('off')
  fireEvent.click(await button('Create VM'))
  fireEvent.click(await button('Start'))
  await screen.findByText('Test file verified after restart')
  fireEvent.click(await button('Shut down'))
  await screen.findByText('Stopped')
  expect(calls).toEqual([{ action: 'create', network: 'off' }, { action: 'start', id }, { action: 'stop', id }])
})

it('requires explicit selection for the isolated network and hides controls on denial', async () => {
  const request = vi.fn()
    .mockResolvedValueOnce(Response.json({ state: 'empty' }))
    .mockResolvedValueOnce(Response.json({ detail: '/private/operator' }, { status: 403 }))
  vi.stubGlobal('fetch', request)
  open('csrf', 'de')
  fireEvent.change(await screen.findByRole('combobox'), { target: { value: 'isolated' } })
  fireEvent.click(await button('VM anlegen'))
  expect((await screen.findByRole('alert')).textContent).toContain('Admin')
  expect(JSON.parse(request.mock.calls[1][1].body)).toEqual({ action: 'create', network: 'isolated' })
  expect(document.body.textContent).not.toContain('private/operator')
  expect(screen.queryByRole('combobox')).toBeNull()
})

it('does not replay writes while checking transitions or show unrecognized status data', async () => {
  const request = vi.fn()
    .mockResolvedValueOnce(Response.json(disk))
    .mockResolvedValueOnce(Response.json({ ...disk, state: 'starting' }))
    .mockResolvedValueOnce(Response.json({ ...disk, state: '/private/error' }))
  vi.stubGlobal('fetch', request)
  open()
  fireEvent.click(await button('Start'))
  await screen.findByText('Starting…')
  await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('Refresh'))
  expect(request.mock.calls.map(call => call[1].method)).toEqual(['GET', 'POST', 'GET'])
  expect(document.body.textContent).not.toContain('private/error')
})
