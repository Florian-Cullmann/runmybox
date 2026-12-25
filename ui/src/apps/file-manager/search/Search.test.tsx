import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Language } from '../../../i18n'
import { SessionToken } from '../../../desktop/SessionToken'
import { PhoneView } from '../../../desktop/phone/view'
import Window from '../Window'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const searchPath = '/api/v1/files/search'
const meta = { size: 12, modified: '2026-01-03T02:01:00Z' }
const first = { id: 'a', revision: 'v1' }
const second = { id: 'b', revision: 'v2' }
const txt = { ...meta, ...first, name: 'Report.txt', canRename: true }
const csv = { ...meta, ...second, name: 'Depth.csv', canRename: true }
const button = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
const input = (name: string, value: string) =>
  fireEvent.change(screen.getByRole('searchbox', { name }), { target: { value } })
const search = (value: string) => input('Search file contents', value)
const tick = (ms = 250) => act(async () => { await vi.advanceTimersByTimeAsync(ms) })
const names = () => screen.queryAllByRole('option', { selected: false })
  .filter(row => row.hasAttribute('data-entry')).map(row => row.getAttribute('aria-label'))

async function desktop(phone = false) {
  vi.useFakeTimers()
  const state = {
    allowed: true, rows: [txt, csv],
    search: vi.fn(async () => Response.json([first, second])),
  }
  const fetch = vi.fn(async (path: string, init: RequestInit) => {
    if (path === searchPath) return state.search()
    if (path === '/api/v1/shares') return Response.json(state.allowed ? ['inbox'] : [])
    if (path === '/api/v1/shares/inbox/entries') return Response.json([
      { ...meta, id: 'nested', name: 'Trips', directory: true, revision: 'folder' },
    ])
    if (path === '/api/v1/shares/inbox/entries?folder=nested') {
      return state.allowed ? Response.json(state.rows) : new Response('private failure', { status: 404 })
    }
    if (path.includes('/files/uploads/')) return Response.json([])
    if (path.includes('/content?')) return new Response('Opened text')
    throw new Error('unexpected path ' + init.method + ' ' + path)
  })
  vi.stubGlobal('fetch', fetch)
  const tree = (lang: string) =>
    <Language value={lang}><SessionToken value="bound"><PhoneView value={phone}><Window /></PhoneView></SessionToken></Language>
  const ui = render(tree('en'))
  await tick(0)
  expect(screen.queryByRole('button', { name: 'Search file contents' })).toBeNull()
  for (const name of ['inbox', 'Trips']) {
    const row = screen.getByRole('option', { name })
    if (phone) fireEvent.click(row)
    else fireEvent.doubleClick(row)
  }
  if (phone) button('Search this folder')
  button('Search file contents')
  return { state, fetch, german: () => ui.rerender(tree('de')) }
}

it('combines the name and type filters in the active folder without fetching file contents', async () => {
  const { state, fetch } = await desktop()
  search('P')
  search('  Pier 42  ')
  await tick(249)
  expect(state.search).not.toHaveBeenCalled()
  expect(screen.queryByText(/Items ·/)).toBeNull()
  await tick(1)
  expect(names()).toEqual(['Depth.csv', 'Report.txt'])
  expect(fetch).toHaveBeenCalledWith(searchPath, expect.objectContaining({
    method: 'POST', cache: 'no-store', headers: expect.objectContaining({ 'X-CSRF-Token': 'bound' }),
    body: JSON.stringify({ share: 'inbox', folder: 'nested', query: 'Pier 42', format: '' }),
  }))
  input('Filter by name', 'REPORT')
  expect(names()).toEqual(['Report.txt'])
  expect(screen.getByText(/Items · 1/)).toBeTruthy()
  state.search.mockResolvedValueOnce(Response.json([second]))
  fireEvent.change(screen.getByRole('combobox', { name: 'File type' }), { target: { value: 'csv' } })
  expect(screen.queryByText(/Items ·/)).toBeNull()
  await tick()
  expect(screen.getByText('No matching items.')).toBeTruthy()
  expect(String(fetch.mock.calls.filter(([url]) => url === searchPath)[1][1].body)).toContain('"format":"csv"')
  input('Filter by name', '')
  expect(names()).toEqual(['Depth.csv'])
  expect(fetch.mock.calls.some(([url]) => url.includes('/content') || url.includes('Pier'))).toBe(false)
  button('Search file contents')
  expect(names()).toEqual(['Depth.csv', 'Report.txt'])
})

it('rejects late answers, including a repeated term and a switch to a new tab', async () => {
  const { state, fetch } = await desktop()
  let finish!: (response: Response) => void
  state.search.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  search('bay')
  await tick()
  const pending = fetch.mock.calls.find(([url]) => url === searchPath)![1]
  search('other')
  search('bay')
  expect(pending.signal?.aborted).toBe(true)
  state.search.mockResolvedValueOnce(Response.json([]))
  await tick()
  await act(async () => finish(Response.json([first])))
  expect(screen.getByText('No matching items.')).toBeTruthy()
  state.search.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  search('elsewhere')
  await tick()
  button('New tab')
  input('Filter by name', 'absent')
  await act(async () => finish(Response.json([first])))
  expect(screen.queryByText('Report.txt')).toBeNull()
  expect(screen.queryByRole('combobox', { name: 'File type' })).toBeNull()
})

it('keeps split panes independent and clears the content filter on navigation', async () => {
  const { state } = await desktop()
  state.search.mockResolvedValueOnce(Response.json([first]))
  search('pier')
  await tick()
  button('Split view')
  const left = within(screen.getByRole('group', { name: 'First pane' }))
  const right = within(screen.getByRole('group', { name: 'Second pane' }))
  expect(left.queryByText('Depth.csv')).toBeNull()
  expect(right.getByText('Depth.csv')).toBeTruthy()
  fireEvent.click(right.getByRole('button', { name: 'Trips' }))
  expect(screen.queryByRole('combobox')).toBeNull()
  fireEvent.click(left.getByRole('button', { name: 'Trips' }))
  button('Up')
  expect(left.queryByText('Report.txt')).toBeNull()
  expect(screen.queryByRole('combobox')).toBeNull()
})

it('rechecks metadata only, drops previews and counts on change, then forgets a revoked folder', async () => {
  const { state } = await desktop()
  state.search.mockResolvedValueOnce(Response.json([first]))
  search('pier')
  await tick()
  fireEvent.doubleClick(screen.getByRole('option', { name: 'Report.txt' }))
  await tick(5000)
  expect(screen.getByText('Opened text')).toBeTruthy()
  expect(state.search).toHaveBeenCalledTimes(1)
  state.rows = [{ ...txt, name: 'New.txt', revision: 'v3' }]
  state.search.mockResolvedValueOnce(Response.json([{ id: 'a', revision: 'v3' }]))
  await tick(5000)
  expect(screen.queryByText('Opened text')).toBeNull()
  expect(screen.queryByText(/Items ·/)).toBeNull()
  expect(screen.queryByText('Report.txt')).toBeNull()
  await tick()
  expect(screen.getByRole('option', { name: 'New.txt' })).toBeTruthy()
  state.allowed = false
  await tick(5000)
  for (const text of ['New.txt', 'Opened text', 'private failure', 'Trips', 'inbox']) {
    expect(document.body.textContent).not.toContain(text)
  }
  expect(screen.queryByRole('combobox')).toBeNull()
})

it('abandons a pending search on refresh and requires fresh results after tab suspension', async () => {
  const { state, fetch } = await desktop()
  let finish!: (response: Response) => void
  state.search.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
  search('pier')
  await tick()
  button('Refresh')
  await tick(0)
  state.search.mockResolvedValueOnce(Response.json([second]))
  await tick()
  await act(async () => finish(Response.json([first])))
  expect(names()).toEqual(['Depth.csv'])

  const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
  fireEvent(document, new Event('visibilitychange'))
  const requests = fetch.mock.calls.length
  await tick(10000)
  expect(names()).toEqual([])
  expect(screen.queryByText(/Items ·/)).toBeNull()
  expect(fetch).toHaveBeenCalledTimes(requests)
  hidden.mockReturnValue(false)
  state.search.mockResolvedValueOnce(Response.json([]))
  fireEvent(document, new Event('visibilitychange'))
  expect(names()).toEqual([])
  await tick()
  expect(screen.getByText('No matching items.')).toBeTruthy()
})

it('fails closed on a stale revision or network failure', async () => {
  const { state } = await desktop()
  state.search.mockImplementation(async () => Response.json([first, { ...second, revision: 'stale' }]))
  search('pier')
  await tick()
  await tick()
  expect(screen.getByRole('alert').textContent).toContain('Search unavailable')
  expect(names()).toEqual([])
  expect(screen.queryByText(/Items ·/)).toBeNull()
  state.search.mockRejectedValueOnce(new Error('private failure'))
  button('Refresh')
  await tick(0)
  await tick()
  expect(screen.getByRole('alert').textContent).toContain('Search unavailable')
  expect(document.body.textContent).not.toContain('private failure')
})

it('offers the same filters on a phone and switches search labels to German', async () => {
  const { german } = await desktop(true)
  search('pier')
  await tick()
  expect(names()).toEqual(['Depth.csv', 'Report.txt'])
  german()
  await tick(0)
  await tick()
  expect(screen.getByRole('searchbox', { name: 'Dateiinhalte durchsuchen' })).toBeTruthy()
  expect(screen.getByRole('combobox', { name: 'Dateityp' })).toBeTruthy()
  button('Schließen')
  expect(screen.queryByRole('combobox')).toBeNull()
})
