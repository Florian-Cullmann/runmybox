import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../../../desktop/SessionToken'
import Panel from './Panel'

const mib = 2 ** 20
const ready = {
  phase: 'ready', health: 'healthy', capacity: 970 * mib, available: 202 * mib,
  projected: 1455 * mib, component: 511 * mib, offset: mib, payload: 768 * mib,
  drives: [512, 640, 1280, 896, 511].map((size, index) => ({
    bytes: size * mib, id: 'ABCDE'[index] + '-FBBE45',
    role: index < 3 ? 'member' : index === 3 ? 'candidate' : 'small',
  })),
}

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function show(...responses: Response[]) {
  const calls: object[] = []
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    calls.push([path, new Headers(init.headers).get('X-CSRF-Token'), init.body && JSON.parse(String(init.body))])
    return responses.shift()
  })
  render(<SessionToken value="bound"><Panel modules={{}} active="storage" select={vi.fn()} /></SessionToken>)
  return calls
}

it('shows the specific test drive, capacity and risk and cancels without adding', async () => {
  const calls = show(Response.json({ view: ready }), Response.json({ view: ready, token: 'once' }),
    Response.json({ view: ready }))
  await screen.findByText('Too small · 512 MiB required')
  expect(screen.getAllByText('Review')).toHaveLength(1)
  fireEvent.click(screen.getByText('Review'))
  await screen.findByText(/Add test drive D-FBBE45/)
  screen.getByText('1,455 MiB')
  screen.getByText(/All 768 MiB/)
  screen.getByText(/data loss/)
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Add drive' }).disabled).toBe(true)
  fireEvent.click(screen.getByText('Cancel'))
  await screen.findByText('Review')
  expect(calls).toEqual([
    ['/api/v1/storage', 'bound', undefined],
    ['/api/v1/storage/review', 'bound', { target: 'D-FBBE45' }],
    ['/api/v1/storage/cancel', 'bound', { target: 'D-FBBE45', token: 'once' }],
  ])
})

it('requires explicit consent and polls only status through completion', async () => {
  const calls = show(Response.json({ view: ready }), Response.json({ view: ready, token: 'once' }),
    Response.json({ view: { ...ready, phase: 'reshaping', health: 'busy', progress: 35 } }),
    Response.json({ view: { ...ready, phase: 'done', durationMs: 5300, verified: 96 } }))
  fireEvent.click(await screen.findByText('Review'))
  fireEvent.click(await screen.findByRole('checkbox', { name: /erase and add D-FBBE45/ }))
  fireEvent.click(screen.getByText('Add drive'))
  await screen.findByText('Redistributing data 35%')
  expect(screen.queryByText('Add drive')).toBeNull()
  await screen.findByText(/96 files and access rules verified in 5.3 s/)
  expect(calls.slice(2)).toEqual([
    ['/api/v1/storage/confirm', 'bound', { target: 'D-FBBE45', token: 'once', acknowledge: true }],
    ['/api/v1/storage', 'bound', undefined],
  ])
})

it('removes stale confirmation and never retries a write automatically', async () => {
  const calls = show(Response.json({ view: ready }), Response.json({ view: ready, token: 'once' }),
    Response.json({ code: 'REVIEW_EXPIRED' }, { status: 409 }), Response.json({ view: ready }))
  fireEvent.click(await screen.findByText('Review'))
  fireEvent.click(await screen.findByRole('checkbox'))
  fireEvent.click(screen.getByText('Add drive'))
  await screen.findByText(/review expired/)
  expect(screen.queryByRole('checkbox')).toBeNull()
  fireEvent.click(screen.getByText('Refresh'))
  await screen.findByText('Review')
  expect(calls).toHaveLength(4)
})

it('blocks review during reduced protection and clears the view after access loss', async () => {
  show(Response.json({ view: { ...ready, health: 'reduced' } }),
    Response.json({ code: 'ACCESS_DENIED' }, { status: 403 }))
  await screen.findByText('Protection reduced')
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Review' }).disabled).toBe(true)
  fireEvent.click(screen.getByText('Refresh'))
  await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('administrators'))
  expect(screen.queryByText('D-FBBE45')).toBeNull()
})
