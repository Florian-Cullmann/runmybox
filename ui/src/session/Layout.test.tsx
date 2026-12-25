import { StrictMode } from 'react'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { DesktopLayout } from '../desktop/layout'
import { registry } from '../desktop/registry'
import { AuthenticatedDesktop } from './ServerDesktop'

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const normal = { left: 810, top: 350, width: 520, height: 320 }
const first = { appId: 'stopwatch', number: 2, normal, mode: 'left', layer: 2,
  context: { version: 1, data: { elapsed: 12500, started: null } } } as const
const second = { ...first, number: 5, mode: 'right', layer: 1,
  context: { version: 1, data: { elapsed: 4200, started: null } } } as const
const layout: DesktopLayout = { version: 1, revision: 3, windows: [first, second] }

function deferredResponse() {
  let resolve!: (response: Response) => void
  const promise = new Promise<Response>(finish => { resolve = finish })
  return { promise, resolve }
}

function server(initial = layout) {
  const put = vi.fn<(options: RequestInit) => Promise<Response>>()
  put.mockResolvedValue(new Response(null, { status: 204 }))
  const request = vi.fn(async (url: string, options: RequestInit) => {
    if (url === '/api/v1/session') return Response.json({ user: 'robin', csrf: 'sample', remainingMs: 1800000 })
    if (url !== '/api/v1/desktop/layout' || (options.headers as Record<string, string>)['X-CSRF-Token'] !== 'sample') {
      return new Response(null, { status: 403 })
    }
    return options.method === 'PUT' ? put(options) : Response.json(initial)
  })
  vi.stubGlobal('fetch', request)
  return put
}

async function desktop(width = 900, height = 550) {
  vi.stubGlobal('innerWidth', width)
  vi.stubGlobal('innerHeight', height)
  const view = render(<StrictMode><AuthenticatedDesktop apps={registry.apps} /></StrictMode>)
  await screen.findByLabelText('Taskbar')
  return view
}

function click(label: string) {
  fireEvent.click(screen.getByLabelText(label))
}

it.each([1440, 801, 375])('restores two instances, focus and normal bounds at %i px without resaving', async width => {
  const put = server()
  await desktop(width, 720)
  const left = screen.getByRole('region', { name: 'Stopwatch 2' })
  const right = screen.getByRole('region', { name: 'Stopwatch 5' })
  expect((await within(left).findByRole('timer')).textContent).toBe('00:12.5')
  expect(within(right).getByRole('timer').textContent).toBe('00:04.2')
  expect(screen.getByLabelText('Switch to Stopwatch 2').getAttribute('aria-current')).toBe('true')
  expect(left.style.zIndex).toBe('2')
  const split = width < 572 ? 0 : Math.floor(width / 2)
  expect(left.style.width).toBe((split || width) + 'px')
  expect(right.style.left).toBe(split + 'px')
  expect(right.style.width).toBe(width - split + 'px')
  expect(put).not.toHaveBeenCalled()
  click('Restore Stopwatch 2')
  expect(left.style.width).toBe(Math.min(520, width) + 'px')
  expect(left.style.left).toBe(Math.min(810, Math.max(0, width - 520)) + 'px')
  expect(JSON.parse(String(put.mock.calls[0][0].body)).windows[0]).toEqual({ ...first, mode: 'normal' })
  click('Open Stopwatch')
  expect(screen.getByLabelText('Switch to Stopwatch 6')).toBeTruthy()
})

it('preserves minimized and maximized state and writes only the newest queued change', async () => {
  const put = server({ ...layout, windows: [{ ...first, layer: 0, mode: 'maximized' }, second] })
  const pending = deferredResponse()
  put.mockReturnValueOnce(pending.promise)
  await desktop()
  expect(screen.queryByRole('region', { name: 'Stopwatch 2' })).toBeNull()
  click('Switch to Stopwatch 2')
  expect(screen.getByLabelText('Stopwatch 2').style.width).toBe('900px')
  click('Minimize Stopwatch 5')
  click('Close Stopwatch 2')
  expect(put).toHaveBeenCalledTimes(1)
  await act(async () => pending.resolve(new Response(null, { status: 204 })))
  expect(put).toHaveBeenCalledTimes(2)
  expect(JSON.parse(String(put.mock.calls[1][0].body))).toEqual({
    version: 1, revision: 4, windows: [{ ...second, layer: 0 }],
  })
})

it('never sends Notes input, URLs or browser storage as layout context', async () => {
  const persistent = { setItem: vi.fn() }
  vi.stubGlobal('localStorage', persistent)
  const put = server({ ...layout, windows: [] })
  await desktop()
  click('Open Notes')
  const input = await screen.findByLabelText('Note text')
  fireEvent.change(input, { target: { value: 'sample-private-draft' } })
  expect(put).toHaveBeenCalledTimes(1)
  click('Open Browser')
  const address = await screen.findByLabelText('Web address')
  fireEvent.change(address, { target: { value: 'https://private.invalid' } })
  click('Minimize Browser 1')
  await waitFor(() => expect(put.mock.calls.length).toBeGreaterThan(1))
  for (const [options] of put.mock.calls) {
    expect(options.body).not.toMatch(/context|sample-private|private.invalid|robin|sample|title/)
  }
  expect(Object.keys(sessionStorage)).toEqual(['language'])
  expect(persistent.setItem).not.toHaveBeenCalled()
})

it('skips missing apps, duplicate IDs and unsafe context without replaying or replacing them', async () => {
  const put = server({ ...layout, windows: [
    { ...first, appId: 'uninstalled' }, first, first,
    { ...second, appId: 'browser', context: { version: 1, data: 'https://private.invalid' } },
  ] })
  await desktop()
  await screen.findByText('Sample pages')
  expect(screen.getAllByRole('region')).toHaveLength(2)
  expect(screen.queryByTitle('Requested page')).toBeNull()
  expect(document.body.innerHTML).not.toMatch(/private.invalid|uninstalled/)
  expect(screen.getByRole('alert').textContent).toContain('could not be restored')
  click('Close Browser 5')
  expect(put).not.toHaveBeenCalled()
})

it('keeps saving paused after dismissing a revision conflict', async () => {
  const put = server()
  put.mockResolvedValueOnce(new Response(null, { status: 409 }))
  await desktop()
  click('Close Stopwatch 5')
  expect((await screen.findByRole('alert')).textContent).toContain('Another session')
  click('Notifications, 1 unread')
  click('Dismiss notification about Desktop layout')
  click('Close notifications')
  click('Close Stopwatch 2')
  expect(put).toHaveBeenCalledTimes(1)
})

it('hides the desktop on sign-out and finishes pending placement changes before logout', async () => {
  const put = server()
  const pending = deferredResponse()
  put.mockReturnValueOnce(pending.promise)
  vi.stubGlobal('confirm', () => true)
  await desktop()
  click('Close Stopwatch 5')
  click('Minimize Stopwatch 2')
  click('Sign out')
  expect(screen.queryByLabelText('Taskbar')).toBeNull()
  const methods = () => vi.mocked(fetch).mock.calls.map(([, options]) => options?.method)
  expect(methods()).not.toContain('DELETE')
  await act(async () => pending.resolve(new Response(null, { status: 204 })))
  expect(methods().slice(-3)).toEqual(['PUT', 'PUT', 'DELETE'])
  expect(JSON.parse(String(put.mock.calls[1][0].body)).windows).toEqual([{ ...first, layer: 0 }])
})

it('rejects a late layout if its session has already been replaced', async () => {
  const pending = deferredResponse()
  const request = vi.fn<typeof fetch>()
    .mockResolvedValueOnce(Response.json({ user: 'robin', csrf: 'old', remainingMs: 1800000 }))
    .mockReturnValueOnce(pending.promise)
    .mockResolvedValueOnce(Response.json({ user: 'morgan', csrf: 'new', remainingMs: 1800000 }))
    .mockResolvedValueOnce(Response.json({ ...layout, windows: [] }))
  vi.stubGlobal('fetch', request)
  const firstView = render(<AuthenticatedDesktop apps={registry.apps} />)
  await waitFor(() => expect(request).toHaveBeenCalledTimes(2))
  firstView.unmount()
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByText('morgan')
  await act(async () => pending.resolve(Response.json(layout)))
  expect(screen.queryByText('robin')).toBeNull()
  expect(screen.queryByRole('region')).toBeNull()
  expect(request).toHaveBeenCalledTimes(4)
})

it('projects shortcuts on a smaller desktop and saves only completed edits alongside the wallpaper', async () => {
  const notes = { appId: 'notes', left: 1100, top: 540 }
  const put = server({ ...layout, windows: [], preferences: { wallpaper: 'iris', shortcuts: [notes] } })
  const small = await desktop(375, 400)
  const icon = () => screen.getByLabelText('Open Notes')
  expect(parseInt(icon().style.left)).toBeLessThan(300)
  expect(parseInt(icon().style.top)).toBeLessThan(300)
  const other = screen.getByLabelText('Open Browser')
  fireEvent.keyDown(other, { key: 'm' })
  fireEvent.keyDown(other, { key: 'ArrowRight' })
  expect(put).not.toHaveBeenCalled()
  fireEvent.keyDown(other, { key: 'Enter' })
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const saved = JSON.parse(String(put.mock.calls[0][0].body))
  expect(saved.preferences).toEqual({ wallpaper: 'iris', shortcuts: [
    { appId: 'browser', left: parseInt(other.style.left), top: parseInt(other.style.top) }, notes,
  ] })
  small.unmount()
  const reload = server(saved)
  await desktop(1280, 720)
  expect(icon().style.left).toBe('1100px')
  expect(icon().style.top).toBe('540px')
  expect(reload).not.toHaveBeenCalled()
  fireEvent.contextMenu(icon())
  fireEvent.click(screen.getByRole('menuitem', { name: 'Reset all shortcuts' }))
  expect(JSON.parse(String(reload.mock.calls[0][0].body)).preferences).toEqual({ wallpaper: 'iris', shortcuts: [] })
})
