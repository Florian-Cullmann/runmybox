import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { HealthCheck, HealthView } from '../../../../desktop/health'
import { registry } from '../../../../desktop/registry'
import { AuthenticatedDesktop } from '../../../../session/ServerDesktop'

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function server(canMonitor = true, muted = false) {
  const view: HealthView = { source: 'simulation', used: 68, checks: [
    { resource: 'space', level: 'ok' }, { resource: 'drive', level: 'ok' },
    { resource: 'service', level: 'ok' }, { resource: 'backup', level: 'ok' },
  ] }
  let id = 0
  function change(index: number, level: HealthCheck['level']) {
    view.checks[index] = { resource: view.checks[index].resource, level, id: ++id, changed: Date.now() }
  }
  const health = vi.fn(async (init: RequestInit) => {
    if (init.method === 'POST') {
      const { acknowledge } = JSON.parse(String(init.body))
      const check = view.checks.find(c => c.id === acknowledge)
      if (!check) return new Response(null, { status: 409 })
      check.acknowledged = true
    }
    return Response.json({ ...view, detail: '/private/path' })
  })
  const writes: string[] = []
  const request = vi.fn(async (url: string, init: RequestInit) => {
    if (url === '/api/v1/session') return Response.json({ user: 'robin', csrf: 'sample-token', remainingMs: 1800000 })
    if (url === '/api/v1/access') return Response.json({ user: 'robin', folders: [], users: [], groups: [], revision: 1 })
    if (url === '/api/v1/desktop/layout') {
      if (init.method === 'PUT') writes.push(String(init.body))
      return Response.json({ version: 1, revision: 0, windows: [], canMonitor, preferences: { muteHealth: muted } })
    }
    if (url === '/api/v1/health') return health(init)
    throw new Error('offline')
  })
  vi.stubGlobal('fetch', request)
  return { view, change, health, writes, request }
}

const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))

async function openSettings() {
  fireEvent.click(await screen.findByLabelText('Open Settings'))
  await screen.findByLabelText('Groups')
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'warnings' } })
  click('System health')
}

it('delivers offline before Settings opens, separates dismissal from acknowledgement and reports recovery', async () => {
  const { change, health, request, view, writes } = server()
  change(1, 'critical')
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByLabelText('Notifications, 1 unread')
  expect(screen.getByRole('alert').textContent).toContain('Simulation · Test drive 2')
  click('Notifications, 1 unread')
  click('Dismiss notification about Simulation · Test drive 2')
  click('Close notifications')
  await openSettings()
  expect(screen.getByText('Simulated signals')).toBeTruthy()
  expect(screen.getByText(/Check its connection/)).toBeTruthy()
  view.used = 73
  click('Refresh')
  await screen.findByText('73% used')
  expect(screen.getByLabelText('Notifications')).toBeTruthy()
  click('Acknowledge Test drive 2')
  await screen.findByText('Acknowledged')
  expect(screen.getByText('Critical')).toBeTruthy()
  expect(health.mock.calls.filter(([init]) => init.method === 'POST')).toEqual([[expect.objectContaining({
    body: '{"acknowledge":1}', headers: expect.objectContaining({ 'X-CSRF-Token': 'sample-token' }),
  })]])
  change(1, 'recovered')
  click('Refresh')
  await screen.findByLabelText('Notifications, 1 unread')
  expect(screen.queryByText('Acknowledged')).toBeNull()
  click('Notifications, 1 unread')
  const notices = within(screen.getByRole('dialog'))
  expect(notices.getByText('Recovered')).toBeTruthy()
  expect(notices.getAllByRole('listitem')).toHaveLength(1)
  expect(request.mock.calls.every(([url]) => url.startsWith('/api/v1/'))).toBe(true)
  expect(document.body.innerHTML + writes.join('')).not.toMatch(/sample-token|private\/path/)
  expect(writes.join('')).not.toMatch(/acknowledge|critical|changed|canMonitor/)
  expect(Object.keys(sessionStorage)).toEqual(['language'])
})

it('preserves local details when muted and translates active notices without saving alert data', async () => {
  const { view, change, writes } = server(true, true)
  change(0, 'warning')
  view.used = 90
  change(2, 'critical')
  change(3, 'critical')
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await openSettings()
  expect(screen.queryByRole('alert')).toBeNull()
  expect(screen.getByText('90% used')).toBeTruthy()
  expect(screen.getByLabelText('Notifications')).toBeTruthy()
  fireEvent.click(screen.getByRole('checkbox', { checked: false }))
  await screen.findByLabelText('Notifications, 3 unread')
  await waitFor(() => expect(JSON.parse(writes.at(-1)!).preferences).toEqual({ muteHealth: false }))
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  click('Benachrichtigungen, 3 ungelesen')
  const notices = within(screen.getByRole('dialog'))
  expect(notices.getByText(/Die Sicherung ist fehlgeschlagen/)).toBeTruthy()
  expect(notices.getByText(/Der Speicher wird knapp/)).toBeTruthy()
  expect(notices.getByText(/Der Dienst ist nicht erreichbar/)).toBeTruthy()
  click('Benachrichtigungen schließen')
  fireEvent.click(screen.getByRole('checkbox'))
  click('Benachrichtigungen')
  expect(screen.getByText('Keine Benachrichtigungen')).toBeTruthy()
  expect(screen.getByText(/Die Sicherung ist fehlgeschlagen/)).toBeTruthy()
  await waitFor(() => expect(JSON.parse(writes.at(-1)!).preferences).toEqual({ muteHealth: true }))
})

it('blocks stale acknowledgement, keeps the last reading on failure and clears alerts on access loss', async () => {
  const { change, health, view } = server()
  change(0, 'warning')
  view.used = 90
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await openSettings()
  change(0, 'critical')
  view.used = 98
  click('Acknowledge Test pool')
  await screen.findByText(/The warning changed/)
  expect(screen.getByLabelText<HTMLButtonElement>('Acknowledge Test pool').disabled).toBe(true)
  click('Refresh')
  await screen.findByText('98% used')
  expect(screen.queryByText('Acknowledged')).toBeNull()
  health.mockResolvedValueOnce(Response.json({ source: 'secret-name', checks: [] }))
  click('Refresh')
  await screen.findByText(/Could not update/)
  expect(screen.getByText('98% used')).toBeTruthy()
  expect(document.body.textContent).not.toContain('secret-name')
  health.mockResolvedValueOnce(new Response(null, { status: 403 }))
  click('Refresh')
  await screen.findByText(/Only administrators/)
  expect(screen.queryByText('98% used')).toBeNull()
  expect(screen.getByLabelText('Notifications')).toBeTruthy()
})

it('keeps drive and interrupted update alerts together on the deployment pool', async () => {
  const { view, change } = server()
  view.source = 'pool'
  view.checks.push({ resource: 'update', level: 'ok' })
  change(1, 'critical')
  change(4, 'warning')
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByLabelText('Notifications, 2 unread')
  await openSettings()
  expect(screen.getByLabelText('Acknowledge Pool drives')).toBeTruthy()
  expect(screen.getByLabelText('Acknowledge System update')).toBeTruthy()
  click('Acknowledge System update')
  await screen.findByText('Acknowledged')
  expect(screen.getByLabelText<HTMLButtonElement>('Acknowledge Pool drives').disabled).toBe(false)
  view.checks[4] = { resource: 'service', level: 'ok' }
  click('Refresh')
  await screen.findByText(/Could not update/)
})

it('does not request system signals for a member', async () => {
  const { health } = server(false)
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await openSettings()
  expect(screen.getByText(/Only administrators/)).toBeTruthy()
  expect(health).not.toHaveBeenCalled()
})

it('polls without user activity, skips overlapping requests and aborts when the desktop goes away', async () => {
  const { change, health } = server()
  const timers = vi.spyOn(window, 'setInterval')
  const desktop = render(<AuthenticatedDesktop apps={registry.apps} />)
  await waitFor(() => expect(health).toHaveBeenCalledOnce())
  const [poll] = timers.mock.calls.find(([, ms]) => ms === 3000)!
  change(3, 'critical')
  await act(async () => poll())
  expect(screen.getByRole('alert').textContent).toContain('The backup failed')
  health.mockImplementationOnce(() => new Promise(() => {}))
  act(() => { poll(); poll() })
  expect(health).toHaveBeenCalledTimes(3)
  expect(health.mock.calls.every(([init]) => init.method === 'GET')).toBe(true)
  desktop.unmount()
  expect(health.mock.calls.at(-1)![0].signal?.aborted).toBe(true)
})

it('distinguishes the registered volume from simulated inputs and leaves stale faults visible', async () => {
  const { view, change } = server()
  view.source = 'folders'
  view.used = undefined
  change(0, 'critical')
  view.checks[0].stale = true
  view.checks[1].level = 'unmonitored'
  change(2, 'critical')
  view.checks[3].level = 'unmonitored'
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await openSettings()
  expect(screen.getByText('Local folder volume')).toBeTruthy()
  expect(screen.getAllByText('Not monitored')).toHaveLength(2)
  expect(screen.getByText('Last known state')).toBeTruthy()
  expect(screen.getByLabelText<HTMLButtonElement>('Acknowledge Folder storage').disabled).toBe(true)
  expect(screen.getByText(/Check the folder mount/)).toBeTruthy()
  expect(screen.queryByText(/Simulat/)).toBeNull()
})

it('identifies a full boot medium on the desktop and in Settings', async () => {
  const { change, view } = server()
  view.source = 'boot'
  view.checks = [view.checks[0], view.checks[2], { resource: 'update', level: 'ok' }]
  view.used = 99
  change(0, 'critical')
  render(<AuthenticatedDesktop apps={registry.apps} />)
  expect((await screen.findByRole('alert')).textContent).toContain('Boot medium')
  await openSettings()
  expect(await screen.findByText('99% used')).toBeTruthy()
  expect(screen.getByLabelText('Acknowledge Boot medium')).toBeTruthy()
  expect(screen.getAllByText(/Keep both versions/).length).toBeGreaterThan(0)
})

it('shows a failed update locally and allows individual acknowledgement', async () => {
  const { change, view } = server()
  view.source = 'boot'
  view.checks = [view.checks[0], view.checks[2], { resource: 'update', level: 'ok' }]
  change(2, 'warning')
  render(<AuthenticatedDesktop apps={registry.apps} />)
  expect((await screen.findByRole('alert')).textContent).toContain('An update did not finish')
  await openSettings()
  click('Acknowledge System update')
  await screen.findByLabelText('Notifications')
  expect(screen.getByText('System update')).toBeTruthy()
})
