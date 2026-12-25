import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../../../desktop/SessionToken'
import { Language } from '../../../../i18n'
import Panel from './Panel'
import type { View } from './Recovery'

const point = {
  id: 'checked', created: '2026-01-01T10:00:00Z',
  items: ['Reports', 'Reports/brief.txt', 'Reports/count.csv', 'Surveys', 'Surveys/notes.txt',
    'Surveys/depth.csv', 'settings.json', 'ledger.json'],
}
const base = { online: true, failed: false, incomplete: 0, corrupt: 0, points: [] }
const folder = { ...base, policy: { every: 1, hours: 48, days: 30 } }
const target = { ...base, plan: { every: 0, keep: 5 } }
const view: View = {
  hour: '2026-01-01T12:00:00Z', source: true, revision: 1,
  stores: [
    { ...folder, id: 'Reports', points: [{ ...point, items: point.items.slice(0, 3) }] },
    { ...folder, id: 'Surveys' },
    { ...target, id: 'A' },
    { ...target, id: 'B', points: [point] },
  ],
}

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function show(responses: Response[], language = 'en') {
  const calls: object[] = []
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    calls.push([path, new Headers(init.headers).get('X-CSRF-Token'), init.body && JSON.parse(String(init.body))])
    return responses.shift()
  })
  render(<Language value={language}><SessionToken value="bound">
    <Panel modules={{}} active="backups" select={vi.fn()} />
  </SessionToken></Language>)
  return calls
}

it('keeps per-folder version controls separate from opt-in target schedules', async () => {
  const calls = show([Response.json(view), Response.json(view), Response.json(view)])
  const surveys = within(await screen.findByRole('form', { name: 'Surveys' }))
  expect(surveys.getByLabelText<HTMLInputElement>('Keep all (h)').value).toBe('48')
  fireEvent.change(surveys.getByLabelText('Every (h)'), { target: { value: '2' } })
  fireEvent.click(surveys.getByText('Save'))
  await surveys.findByText('Saved')
  fireEvent.click(screen.getByText('Destinations'))
  const b = within(screen.getByRole('form', { name: 'Target B' }))
  expect(b.getByLabelText<HTMLInputElement>('Every (h)').disabled).toBe(true)
  fireEvent.click(b.getByLabelText('Automatic backups'))
  fireEvent.change(b.getByLabelText('Every (h)'), { target: { value: '12' } })
  fireEvent.change(b.getByLabelText('Keep last'), { target: { value: '3' } })
  fireEvent.click(b.getByText('Save'))
  await b.findByText('Saved')
  expect(calls).toEqual([
    ['/api/v1/backups', 'bound', undefined],
    ['/api/v1/backups/policy', 'bound', { store: 'Surveys', policy: { every: 2, hours: 48, days: 30 } }],
    ['/api/v1/backups/plan', 'bound', { store: 'B', plan: { every: 12, keep: 3 } }],
  ])
})

it('excludes damaged points, shows exact scope and permits a separate app restore with the source offline', async () => {
  const offline = { ...view, source: false, stores: view.stores.map(s => s.id === 'B'
    ? { ...s, incomplete: 1, corrupt: 2 }
    : { ...s, online: false, points: [] }) }
  const calls = show([Response.json(offline), Response.json({ ...offline, restored: {
    store: 'B', destination: 'recovered', ageHours: 2, elapsedUs: 623,
    verified: [{ name: 'ledger.json', mode: 384, modified: 1770000000, bytes: 42, sha256: 'checked-hash' }],
  } })])
  fireEvent.click(await screen.findByText('Destinations'))
  const a = within(screen.getByRole('form', { name: 'Target A' }))
  expect(a.getByText<HTMLButtonElement>('Back up now').disabled).toBe(true)
  fireEvent.click(screen.getByText('1 backup'))
  screen.getByText('Excluded · 1 incomplete, 2 damaged')
  screen.getByText('Included items (8)')
  expect(screen.getByLabelText<HTMLSelectElement>('Recovery point').options).toHaveLength(1)
  expect(screen.getByRole<HTMLOptionElement>('option', { name: 'Original location' }).disabled).toBe(true)
  fireEvent.change(screen.getByLabelText('Item to restore'), { target: { value: 'ledger.json' } })
  fireEvent.click(screen.getAllByText('Restore')[1])
  await screen.findByText('Restored and verified')
  screen.getByText(/2 h old · 0.623 ms/)
  screen.getByText(/0600 · .* UTC · 42 B/)
  screen.getByText('checked-hash')
  expect(calls[1]).toEqual(['/api/v1/backups/restore', 'bound',
    { store: 'B', point: 'checked', item: 'ledger.json', destination: 'recovered' }])
})

it('requires new consent after cancellation and drops expired approvals without replay', async () => {
  const pending = (token: string) => Response.json({ ...view,
    confirmation: { token, item: 'Reports', destination: 'source', store: 'Reports', created: point.created, count: 3 } })
  const calls = show([Response.json(view), pending('first'), Response.json(view), pending('second'),
    Response.json({ code: 'REVIEW_EXPIRED' }, { status: 409 })])
  fireEvent.click(await screen.findByText('1 version'))
  for (const action of ['Cancel', 'Replace']) {
    fireEvent.change(await screen.findByLabelText('Restore to'), { target: { value: 'source' } })
    fireEvent.click(screen.getAllByText('Restore')[1])
    const confirm = await screen.findByRole<HTMLButtonElement>('button', { name: 'Replace' })
    expect(confirm.disabled).toBe(true)
    fireEvent.click(screen.getByRole('checkbox'))
    fireEvent.click(screen.getByText(action))
  }
  expect((await screen.findByRole('alert')).textContent).toContain('expired')
  expect(screen.queryByRole('checkbox')).toBeNull()
  expect(calls[2]).toEqual(['/api/v1/backups/cancel', 'bound', { token: 'first' }])
  expect(calls[4]).toEqual(['/api/v1/backups/confirm', 'bound', { token: 'second', acknowledge: true }])
  expect(calls).toHaveLength(5)
})

it('clears stale points and reports failed recovery in German', async () => {
  show([Response.json(view), Response.json({ code: 'RESTORE_FAILED' }, { status: 503 })], 'de')
  fireEvent.click(await screen.findByText('1 Version'))
  fireEvent.click(screen.getAllByText('Wiederherstellen')[1])
  expect((await screen.findByRole('alert')).textContent).toContain('Wiederherstellung fehlgeschlagen')
  expect(screen.queryByRole('combobox')).toBeNull()
})

it('distinguishes an inactive review from authorization loss', async () => {
  show([Response.json({ code: 'BACKUPS_DISABLED' }, { status: 503 }), Response.json({}, { status: 403 })])
  expect((await screen.findByRole('alert')).textContent).toContain('disposable backup review')
  fireEvent.click(screen.getByText('Refresh'))
  await screen.findByText('Only administrators can manage backups.')
  expect(screen.queryByText('Destinations')).toBeNull()
})
