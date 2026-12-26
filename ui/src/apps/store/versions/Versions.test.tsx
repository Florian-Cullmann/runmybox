import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../../desktop/SessionToken'
import { createMessages, Language } from '../../../i18n'
import Store from '../Window'
import type { Choice, VersionView } from './model'
import de from './locales/de.json'
import en from './locales/en.json'

const current = {
  id: 'journal', name: 'Journal', version: '1.0', revision: '1', digest: 'sha256:base',
  image: 'journal@sha256:old', identity: '61001:61001', interval: '', access: [],
}
const data = { count: 2, interval: 5, schema: 1, hash: 'original' }
const read: Choice = {
  ...current, revision: '3', digest: 'sha256:reader', image: 'journal@sha256:reader', schema: 1,
  access: [{ folder: 'field-notes', mode: 'read-only', destination: '/data/field-notes', purpose: 'Read the field note' }],
  key: 'read', action: 'grantUpgrade',
}
const migrate: Choice = {
  ...current, revision: '5', version: '2.0', digest: 'sha256:new', image: 'journal@sha256:new', schema: 2,
  key: 'migrate', action: 'upgrade',
}
const restore: Choice = { ...current, schema: 1, key: 'point', action: 'restore' }
const base: VersionView = { id: 'installation', healthy: true, current, data, choices: [read] }
const migrated: VersionView = {
  ...base, current: migrate, choices: [restore], point: { at: '2026-01-05T05:10:00Z', data },
  data: { count: 3, schema: 2, interval: 6, hash: 'later' },
}

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function show(...states: VersionView[]) {
  const request = vi.fn<typeof fetch>()
  for (const versions of states) {
    request.mockResolvedValueOnce(Response.json({ view: { versions, admin: true, installer: true } }))
  }
  vi.stubGlobal('fetch', request)
  const app = (language: string) => <Language value={language}><SessionToken value="bound"><Store /></SessionToken></Language>
  const ui = render(app('en'))
  return {
    request, language: (value: string) => ui.rerender(app(value)),
    body: (n: number) => JSON.parse(String(request.mock.calls[n][1]?.body)),
  }
}

async function click(name: string) {
  fireEvent.click(await screen.findByRole('button', { name }))
}

it('keeps German labels and placeholders in sync', () => {
  expect(Object.keys(de).sort()).toEqual(Object.keys(en).sort())
  expect(createMessages(en, { './locales/de.json': de }).get('de')).toEqual(de)
})

it('requires explicit approval of the read grant even at the same version', async () => {
  const { body, language, request } = show(base, { ...base, review: { target: read, token: 'grant' } },
    { ...base, current: read, choices: [{ ...restore, action: 'rollback' }] })
  await click('Review change')
  await screen.findByText('After change')
  expect(screen.getByText('1.0 · r1')).toBeTruthy()
  expect(screen.getByText('1.0 · r3')).toBeTruthy()
  expect(screen.getByText('No folder access')).toBeTruthy()
  expect(screen.getByText('/data/field-notes')).toBeTruthy()
  expect(screen.getByText('journal@sha256:reader')).toBeTruthy()
  expect(request.mock.calls[1][1]?.headers).toMatchObject({ 'X-CSRF-Token': 'bound' })
  expect(body(1)).toEqual({ action: 'change', offer: 'read' })
  language('de')
  await click('Lesezugriff erlauben und aktualisieren')
  await screen.findByText('Rückkehr prüfen')
  expect(body(2)).toEqual({ action: 'grantUpgrade', token: 'grant' })
})

it('warns about the recovery test before migration and distinguishes an interrupted start', async () => {
  const state = { ...base, choices: [migrate] }
  const { body } = show(state, { ...state, review: { target: migrate, token: 'next' } }, { ...base, outcome: 'unchanged' })
  await click('Review change')
  await screen.findByText(/test a complete copy/)
  await click('Upgrade')
  expect((await screen.findByRole('alert')).textContent).toContain('previous service is running')
  expect(body(2)).toEqual({ action: 'upgrade', token: 'next' })
})

it('separates compatible rollback from restoring a specific point and binds the later-write warning', async () => {
  const { body, request } = show(migrated, { ...migrated, review: { target: restore, token: 'recover' } },
    { ...base, outcome: 'restore' })
  await screen.findByText(/Direct rollback unavailable/)
  expect(screen.queryByRole('button', { name: 'Review rollback' })).toBeNull()
  await click('Review recovery')
  const button = await screen.findByRole<HTMLButtonElement>('button', { name: 'Restore records and settings' })
  expect(button.disabled).toBe(true)
  expect(screen.getByText(/3 records · 6 s interval/)).toBeTruthy()
  expect(screen.getAllByText(/2 records · 5 s interval/).length).toBeGreaterThan(0)
  expect(request).toHaveBeenCalledTimes(2)
  fireEvent.click(screen.getByRole('checkbox'))
  fireEvent.click(button)
  await screen.findByText(/Restore point active/)
  expect(body(2)).toEqual({ action: 'restore', token: 'recover' })
})

it('cancels the separate recovery decision and never retries a lost reply', async () => {
  const { body, request } = show(migrated, { ...migrated, review: { target: restore, token: 'cancel-me' } })
  await click('Review recovery')
  await click('Cancel')
  expect((await screen.findByRole('alert')).textContent).toContain('Refresh before retrying')
  expect(body(2)).toEqual({ action: 'cancel', token: 'cancel-me' })
  expect(request).toHaveBeenCalledTimes(3)
})

it('keeps withdrawal available when the previous image cannot be deployed', async () => {
  const request = vi.fn<typeof fetch>()
  const reader = { ...base, current: read, canWithdraw: true, choices: [], outcome: 'blocked' }
  const installation = {
    ...read, interval: '5',
    instance: { id: base.id, owner: 'robin', definition: { services: { app: { image: 'pinned' } } } },
  }
  request.mockResolvedValueOnce(Response.json({ view: { versions: reader } }))
    .mockResolvedValueOnce(Response.json({ review: { withdraw: true, token: 'stop', installation } }))
    .mockResolvedValueOnce(Response.json({ view: { versions: { ...base, choices: [], healthy: false, outcome: 'withdrawn' } } }))
  vi.stubGlobal('fetch', request)
  render(<SessionToken value="bound"><Store /></SessionToken>)
  await click('Withdraw access')
  await screen.findByText(/Withdrawing access stops/)
  await click('Withdraw access')
  await screen.findByText(/service is stopped/)
  expect(JSON.parse(String(request.mock.calls[2][1]?.body))).toEqual({ action: 'confirm', token: 'stop' })
})
