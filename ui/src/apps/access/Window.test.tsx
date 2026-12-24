import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../desktop/SessionToken'
import AccessWindow from './Window'

const home = { id: 'home', name: 'robin', private: true }
const shared = { id: 'field', name: 'Field team', private: false }
const admin = {
  user: 'robin', folders: [home, shared], revision: 1,
  users: [{ name: 'robin', active: true, admin: true }, { name: 'morgan', active: true, admin: false }],
  groups: [{ folder: shared, members: ['morgan', 'robin'] }],
}
const impact = { token: 'once', action: 'membership', gain: [], lose: ['morgan'], folders: [shared] }

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function show(...responses: Response[]) {
  const request = vi.fn<typeof fetch>()
  for (const response of responses) request.mockResolvedValueOnce(response)
  vi.stubGlobal('fetch', request)
  render(<SessionToken value="bound"><AccessWindow /></SessionToken>)
  return request
}

async function reviewChange() {
  const button = await screen.findByRole<HTMLButtonElement>('button', { name: 'Review changes' })
  expect(button.disabled).toBe(true)
  fireEvent.click(screen.getByLabelText('morgan'))
  expect(button.disabled).toBe(false)
  fireEvent.click(button)
  await screen.findByRole('group', { name: 'Review changes' })
  expect(screen.getByText('Affected users · 1')).toBeTruthy()
  expect(screen.getByText('Shared folder · Field team')).toBeTruthy()
  expect(screen.getByText('morgan')).toBeTruthy()
  expect(screen.getByText('Loses access')).toBeTruthy()
}

it('asks the server for impact and cancels without committing the edit', async () => {
  const request = show(Response.json(admin), Response.json(impact), Response.json(admin))
  await reviewChange()
  expect(request).toHaveBeenCalledTimes(2)
  const [url, options] = request.mock.calls[1]
  expect(url).toBe('/api/v1/access/review')
  expect(options?.headers).toMatchObject({ 'X-CSRF-Token': 'bound' })
  expect(JSON.parse(String(options?.body))).toEqual({
    revision: 1, action: 'membership', group: 'field', members: ['robin'],
  })
  const cancel = screen.getByRole('button', { name: 'Cancel' })
  expect(document.activeElement).toBe(cancel)
  fireEvent.click(cancel)
  await screen.findByText('Cancelled. Access is unchanged.')
  expect(screen.getByLabelText<HTMLInputElement>('morgan').checked).toBe(true)
  expect(request.mock.calls.map(([url]) => url)).toEqual([
    '/api/v1/access', '/api/v1/access/review', '/api/v1/access/cancel',
  ])
})

it('confirms only the reviewed reference and uses the returned membership', async () => {
  const request = show(Response.json(admin), Response.json(impact),
    Response.json({ ...admin, revision: 2, groups: [{ folder: shared, members: ['robin'] }] }))
  await reviewChange()
  fireEvent.click(screen.getByRole('button', { name: 'Confirm changes' }))
  await screen.findByText('Changes saved.')
  expect(request).toHaveBeenLastCalledWith('/api/v1/access/confirm', expect.objectContaining({
    method: 'POST', body: JSON.stringify({ token: 'once' }),
  }))
  expect(screen.getByLabelText<HTMLInputElement>('morgan').checked).toBe(false)
})

it('requires a fresh review after a stale response and never replays confirmation', async () => {
  const request = show(Response.json(admin), Response.json(impact),
    Response.json({ code: 'REVIEW_EXPIRED' }, { status: 409 }), Response.json(admin))
  await reviewChange()
  fireEvent.click(screen.getByRole('button', { name: 'Confirm changes' }))
  expect((await screen.findByRole('alert')).textContent).toContain('out of date')
  expect(screen.queryByText('Confirm changes')).toBeNull()
  fireEvent.click(screen.getByText('Refresh'))
  await screen.findByText('Members · 2')
  expect(request.mock.calls.at(-1)?.[0]).toBe('/api/v1/access')
})

it('shows only authorized folders to ordinary users and drops an outdated note on failure', async () => {
  const request = show(Response.json({ user: 'morgan', folders: [shared] }),
    Response.json({ text: 'Field note' }), Response.json({ detail: 'private' }, { status: 404 }))
  const read = await screen.findByText('Read note')
  expect(screen.queryByRole('button', { name: 'Users' })).toBeNull()
  expect(screen.queryByText('New group')).toBeNull()
  fireEvent.click(read)
  await screen.findByText('Field note')
  expect(request.mock.calls[1][0]).toBe('/api/v1/access/folders/field')
  fireEvent.click(read)
  expect((await screen.findByRole('alert')).textContent).not.toContain('private')
  expect(screen.queryByText('Field note')).toBeNull()
})
