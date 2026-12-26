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

const sample = { name: 'Sample Vault', revision: 'ab'.repeat(32), scope: 'Reports', granted: false, uploading: false }
const denied = { ...target, id: 'vault', online: false, app: sample }
const granted = { ...denied, online: true, app: { ...sample, granted: true } }
const withApp = (store: typeof denied, access?: View['access']) =>
  Response.json({ ...view, stores: [...view.stores, store], access })

it('reviews the pinned app and scope before granting or withdrawing access', async () => {
  const calls = show([
    withApp(denied), withApp(denied, { grant: true, token: 'a' }), withApp(denied),
    withApp(denied, { grant: true, token: 'b' }), withApp(granted),
    withApp(granted, { grant: false, token: 'c' }), withApp(denied),
  ])
  fireEvent.click(await screen.findByText('Destinations'))
  const card = () => within(screen.getByRole('form', { name: sample.name }))
  expect(screen.getAllByText('Built-in · All sample items')).toHaveLength(2)
  card().getByText('Local sample app · Encrypted · Reports')
  expect(card().queryByText('Back up now')).toBeNull()
  for (const action of ['Cancel', 'Allow and start']) {
    fireEvent.click(await screen.findByText('Review access'))
    const confirm = await screen.findByText<HTMLButtonElement>('Allow and start')
    expect(confirm.disabled).toBe(true)
    screen.getByText(sample.revision)
    screen.getByText(/encrypted backups of Reports only/)
    screen.getByText(/credentials or the network/)
    expect(screen.getByText<HTMLButtonElement>('Refresh').disabled).toBe(true)
    if (action !== 'Cancel') fireEvent.click(screen.getByRole('checkbox'))
    fireEvent.click(screen.getByText(action))
  }
  fireEvent.click(await screen.findByText('Withdraw access'))
  await screen.findByText(/Any upload in progress will fail/)
  fireEvent.click(screen.getByRole('checkbox'))
  fireEvent.click(screen.getByText('Withdraw access'))
  await screen.findByText('No access')
  expect(card().queryByText('Automatic backups')).toBeNull()
  expect(calls.slice(2)).toEqual([
    ['/api/v1/backups/cancel-access', 'bound', { store: 'vault', token: 'a' }],
    ['/api/v1/backups/review-grant', 'bound', { store: 'vault' }],
    ['/api/v1/backups/confirm-access', 'bound', { store: 'vault', token: 'b', acknowledge: true }],
    ['/api/v1/backups/review-revoke', 'bound', { store: 'vault' }],
    ['/api/v1/backups/confirm-access', 'bound', { store: 'vault', token: 'c', acknowledge: true }],
  ])
})

it('keeps the built-in targets usable after stopping a partial upload and offers only verified Reports items', async () => {
  const failed = { ...granted, failed: true, incomplete: 1 }
  const recovered = { ...failed, points: [{ ...point, items: point.items.slice(0, 3) }] }
  const calls = show([
    withApp(granted), withApp({ ...granted, app: { ...granted.app, uploading: true } }),
    withApp({ ...failed, online: false }), Response.json({ ...view, stores: [...view.stores, recovered] }),
  ], 'de')
  fireEvent.click(await screen.findByText('Sicherungsziele'))
  fireEvent.click(screen.getByText('Teilübertragung testen'))
  await screen.findByText('Upload bei 50 % pausiert')
  fireEvent.click(screen.getByText('App stoppen'))
  await screen.findByText('App gestoppt')
  screen.getByText(/1 unvollständig/)
  screen.getByText('Letzte Sicherung fehlgeschlagen.')
  const card = within(screen.getByRole('form', { name: sample.name }))
  expect(card.getByText<HTMLButtonElement>('Jetzt sichern').disabled).toBe(true)
  expect(within(screen.getByRole('form', { name: 'Ziel A' })).getByText<HTMLButtonElement>('Jetzt sichern').disabled).toBe(false)
  fireEvent.click(screen.getByText('App starten'))
  fireEvent.click(await card.findByText('1 Sicherung'))
  screen.getByText('Sample Vault · Reports')
  expect(screen.getByLabelText<HTMLSelectElement>('Wiederherstellungspunkt').options).toHaveLength(1)
  expect(screen.getByLabelText<HTMLSelectElement>('Auswahl').options).toHaveLength(3)
  expect(calls.slice(1)).toEqual(['pause-upload', 'stop', 'start'].map(op =>
    ['/api/v1/backups/' + op, 'bound', { store: 'vault' }]))
})

it('distinguishes a cleanup warning from a failed upload', async () => {
  const stored = { ...granted, app: { ...granted.app, pruneFailed: true }, points: [point] }
  show([Response.json({ ...view, stores: [...view.stores, stored] })])
  fireEvent.click(await screen.findByText('Destinations'))
  const card = within(screen.getByRole('form', { name: sample.name }))
  expect(card.getByRole('alert').textContent).toContain('Could not remove an older app backup')
  expect(card.getByText<HTMLButtonElement>('1 backup').disabled).toBe(false)
})
