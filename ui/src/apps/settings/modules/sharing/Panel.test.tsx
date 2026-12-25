import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../../../desktop/SessionToken'
import Panel from './Panel'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function show() {
  render(<SessionToken value="bound"><Panel modules={{}} active="sharing" select={vi.fn()} /></SessionToken>)
}

it('limits controls to operators', async () => {
  vi.stubGlobal('fetch', async () => new Response(null, { status: 403 }))
  show()
  expect((await screen.findByRole('alert')).textContent).toContain('administrators')
  expect(screen.queryByText('Enable links')).toBeNull()
})

it('uses the last policy version and revokes by management ID alone', async () => {
  const writes: object[] = []
  const link = { id: 'remove', mode: 'upload', path: 'inbox', expiresAt: '2026-03-01T10:00:00Z' }
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    if (init.body) writes.push({ path, body: JSON.parse(String(init.body)), csrf: new Headers(init.headers).get('X-CSRF-Token') })
    return Response.json({ enabled: writes.length < 2, version: writes.length + 1, links: writes.length ? [] : [link] })
  })
  show()
  fireEvent.click(await screen.findByText('Revoke'))
  await screen.findByText(/No active links/)
  fireEvent.click(screen.getByText('Disable and revoke all'))
  await screen.findByText('Enable links')
  expect(writes).toEqual([
    { path: '/api/v1/links/revoke', body: { id: 'remove' }, csrf: 'bound' },
    { path: '/api/v1/links/policy', body: { enabled: false, version: 2 }, csrf: 'bound' },
  ])
})
