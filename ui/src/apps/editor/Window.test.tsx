import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { WindowServices } from '../../desktop/app'
import { SessionToken } from '../../desktop/SessionToken'
import type { DocumentState, Draft, SharedState, SharedUpdate, Update } from './api'
import { recover } from './recovery'
import Window from './Window'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

const id = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'
const snapshot = { version: 1, data: id }
const saved = 'Saved text\n'
const fileRevision = 'base-file'
const original = { canCollaborate: true, name: 'Field log.txt', saved, fileRevision, drafts: [] }

function mount(fetcher: (path: string, options: RequestInit) => Promise<Response>, restored = true, token = 'request-token') {
  vi.stubGlobal('fetch', fetcher)
  const services: WindowServices = {
    setTitle: vi.fn(), requestFocus: vi.fn(), requestClose: vi.fn(), onBeforeClose: vi.fn(), setMenu: vi.fn(), publishState: vi.fn(),
  }
  const view = render(<SessionToken value={token}>
    <Window windowId="editor-1" focused initialState={restored ? snapshot : undefined} services={services} />
  </SessionToken>)
  return { view, services }
}

it('separates pending text, acknowledged draft and saved file across editor instances', async () => {
  let state: DocumentState = original
  const writes: Update[] = []
  let acknowledge!: () => void
  const pendingResponse = new Promise<void>(resolve => { acknowledge = resolve })
  const fetcher = async (path: string, options: RequestInit) => {
    if (path.endsWith('/documents')) return Response.json([{ id, path: 'inbox / Field log.txt' }])
    expect(path).toBe('/api/v1/editor/documents/' + id)
    if (!options.body) return Response.json(state)
    const update: Update = JSON.parse(String(options.body))
    writes.push(update)
    if (update.action === 'checkpoint') {
      await pendingResponse
      state = { ...state, drafts: [update.draft] }
    } else if (update.action === 'save') {
      state = { ...state, saved: state.drafts[0].text, fileRevision: 'next-file', drafts: [] }
    }
    return Response.json(state)
  }
  const a = mount(fetcher, false)
  fireEvent.click(await screen.findByRole('button', { name: 'inbox / Field log.txt' }))
  const input = await screen.findByRole<HTMLTextAreaElement>('textbox', { name: 'Document text' })
  const text = 'Draft 🧭\nSecond line\n'
  fireEvent.change(input, { target: { value: text, selectionEnd: 8 } })
  expect(screen.getByText('Draft pending confirmation')).toBeTruthy()
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Edit together' }).disabled).toBe(true)
  expect(a.services.publishState).toHaveBeenCalledExactlyOnceWith(snapshot)
  expect(recover({ version: 1, data: { id, text } })).toBeUndefined()
  await waitFor(() => expect(writes).toHaveLength(1))

  const before = mount(fetcher)
  expect((await within(before.view.container).findByRole<HTMLTextAreaElement>('textbox')).value).toBe(saved)
  before.view.unmount()
  acknowledge()
  await screen.findByText('Draft confirmed')
  a.view.unmount()

  mount(fetcher)
  const restored = await screen.findByRole<HTMLTextAreaElement>('textbox', { name: 'Document text' })
  expect(restored.value).toBe(text)
  expect([restored.selectionStart, restored.selectionEnd]).toEqual([8, 8])
  expect(state.saved).toBe(saved)
  fireEvent.click(screen.getByRole('button', { name: 'Save file' }))
  await screen.findByText('File saved')
  expect(state.saved).toBe(text)
  expect(state.drafts).toEqual([])
})

it('shows both draft branches and removes protected text when a new write is denied', async () => {
  const left: Draft = { revision: 'a', fileRevision, cursor: 3, text: 'First variant' }
  const right: Draft = { revision: 'b', fileRevision, cursor: 4, text: 'Second variant' }
  let state = { ...original, drafts: [left, right] }
  mount(async (_path, options) => {
    if (!options.body) return Response.json(state)
    const update: Update = JSON.parse(String(options.body))
    if (update.action === 'choose') {
      expect(update).toMatchObject({ fileRevision, previous: 'b', versions: ['a', 'b'] })
      state = { ...state, drafts: [right] }
      return Response.json(state)
    }
    return new Response(null, { status: 404 })
  })
  expect(await screen.findByDisplayValue(left.text)).toBeTruthy()
  expect(screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Saved file' }).value).toBe(saved)
  fireEvent.change(screen.getByRole('combobox'), { target: { value: 'b' } })
  expect(screen.getByDisplayValue(right.text)).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'Keep this draft' }))
  await screen.findByRole('button', { name: 'Save file' })
  const input = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Document text' })
  expect(input.selectionStart).toBe(4)
  fireEvent.change(input, { target: { value: 'Formerly authorized draft' } })
  await screen.findByText('This file is unavailable or you no longer have write access.')
  expect(screen.queryByRole('textbox')).toBeNull()
  expect(screen.queryByText(original.name)).toBeNull()
})

const shared: SharedState = { name: original.name, text: saved, fileRevision, revision: fileRevision, unsaved: false }
const tick = async () => { await act(async () => { await vi.advanceTimersByTimeAsync(400) }) }

it('keeps private text and cursor out of collaboration and compares both edits on reconnect', async () => {
  vi.useFakeTimers()
  const draft: Draft = { revision: 'private', fileRevision, text: 'Personal notes', cursor: 7 }
  let remote = shared
  let offline = false
  let revoked = false
  let sharedRequests = 0
  const writes: SharedUpdate[] = []
  const fetcher = async (path: string, options: RequestInit) => {
    const headers = new Headers(options.headers)
    const morgan = headers.get('X-CSRF-Token') === 'morgan-session'
    if (path === '/api/v1/editor/documents/' + id) {
      expect(options.body).toBeUndefined()
      return Response.json({ ...original, drafts: morgan ? [draft] : [] })
    }
    sharedRequests++
    expect(path).toBe('/api/v1/editor/shared/' + id)
    if (morgan && revoked) return new Response(null, { status: 404 })
    if (morgan && offline) throw new Error('Disconnected')
    if (!options.body) {
      if (headers.get('If-None-Match') === `"${remote.revision}.${remote.fileRevision}"`) return new Response(null, { status: 304 })
      return Response.json(remote)
    }
    const update: SharedUpdate = JSON.parse(String(options.body))
    writes.push(update)
    if (update.revision !== remote.revision) return Response.json(remote, { status: 409 })
    if (update.action !== 'save') remote = { ...remote, text: update.text, revision: String(writes.length), unsaved: true }
    return Response.json(remote)
  }
  const a = mount(fetcher, true, 'robin-session')
  const b = mount(fetcher, true, 'morgan-session')
  const robin = within(a.view.container)
  const morgan = within(b.view.container)
  await tick()
  expect(morgan.getByDisplayValue(draft.text)).toBeTruthy()
  expect(robin.getByLabelText<HTMLTextAreaElement>('Document text').value).toBe(saved)
  expect(sharedRequests).toBe(0)
  await act(async () => {
    fireEvent.click(robin.getByText('Edit together'))
    fireEvent.click(morgan.getByText('Edit together'))
  })
  expect(morgan.queryByDisplayValue(draft.text)).toBeNull()
  expect(morgan.getByLabelText<HTMLTextAreaElement>('Shared text').value).toBe(saved)
  expect(writes).toEqual([])
  fireEvent.change(robin.getByLabelText('Shared text'), { target: { value: 'Pier 1' } })
  await tick()
  await tick()
  expect(morgan.getByDisplayValue('Pier 1')).toBeTruthy()
  offline = true
  fireEvent.change(morgan.getByLabelText('Shared text'), { target: { value: 'Pier 1 at ten' } })
  fireEvent.change(robin.getByLabelText('Shared text'), { target: { value: 'Pier 2' } })
  await tick()
  expect(morgan.getByRole('alert').textContent).toContain('Reconnecting')
  expect(morgan.getByDisplayValue('Pier 1 at ten')).toBeTruthy()
  offline = false
  await tick()
  expect(morgan.getByLabelText<HTMLTextAreaElement>('Shared text').value).toBe('Pier 2')
  expect(morgan.getByLabelText<HTMLTextAreaElement>('Your version').value).toBe('Pier 1 at ten')
  expect(remote.text).toBe('Pier 2')
  fireEvent.change(morgan.getByLabelText('Your version'), { target: { value: 'Pier 2 at ten' } })
  fireEvent.change(robin.getByLabelText('Shared text'), { target: { value: 'Pier 3' } })
  await tick()
  await tick()
  expect(remote.text).toBe('Pier 3')
  await act(async () => { fireEvent.click(morgan.getByText('Share this version')) })
  expect(morgan.getByLabelText<HTMLTextAreaElement>('Shared text').value).toBe('Pier 3')
  expect(morgan.getByDisplayValue('Pier 2 at ten')).toBeTruthy()
  expect(morgan.getByRole('alert').textContent).toContain('Review the new changes')
  fireEvent.change(morgan.getByLabelText('Your version'), { target: { value: 'Pier 3 at ten' } })
  await act(async () => { fireEvent.click(morgan.getByText('Share this version')) })
  await tick()
  for (const window of [robin, morgan]) expect(window.getByDisplayValue('Pier 3 at ten')).toBeTruthy()
  expect(writes.map(update => update.action)).toEqual(['edit', 'edit', 'edit', 'edit', 'resolve', 'resolve'])
  expect(JSON.stringify(writes)).not.toMatch(/Personal|private|cursor/)
  expect(b.services.publishState).not.toHaveBeenCalled()
  await act(async () => { fireEvent.click(morgan.getByText('Back to private')) })
  expect(morgan.getByDisplayValue<HTMLTextAreaElement>(draft.text).selectionStart).toBe(draft.cursor)
  await act(async () => { fireEvent.click(morgan.getByText('Edit together')) })
  expect(morgan.getByDisplayValue(remote.text)).toBeTruthy()
  revoked = true
  await tick()
  expect(morgan.getByRole('alert').textContent).toContain('no longer have write access')
  expect(morgan.queryByRole('textbox')).toBeNull()
  expect(robin.getByDisplayValue(remote.text)).toBeTruthy()
})

it('preserves input during a delayed response, handles a lost acknowledgment and saves only on request', async () => {
  vi.useFakeTimers()
  let release!: () => void
  const waiting = new Promise<void>(resolve => { release = resolve })
  let remote = shared
  const actions: SharedUpdate[] = []
  mount(async (path, options) => {
    if (path.includes('/documents/')) return Response.json(original)
    if (!options.body) return Response.json(remote)
    const update: SharedUpdate = JSON.parse(String(options.body))
    actions.push(update)
    if (update.revision !== remote.revision) return Response.json(remote, { status: 409 })
    if (update.action === 'save') {
      remote = { ...remote, fileRevision: 'next', revision: 'next', unsaved: false }
    } else {
      remote = { ...remote, text: update.text, revision: String(actions.length), unsaved: true }
      if (actions.length === 1) await waiting
      else throw new Error('Response lost')
    }
    return Response.json(remote)
  })
  await tick()
  await act(async () => { fireEvent.click(screen.getByText('Edit together')) })
  fireEvent.change(screen.getByLabelText('Shared text'), { target: { value: 'F' } })
  await tick()
  fireEvent.change(screen.getByLabelText('Shared text'), { target: { value: 'Final' } })
  await act(async () => { release() })
  expect(screen.getByDisplayValue('Final')).toBeTruthy()
  await tick()
  expect(screen.getByRole('alert').textContent).toContain('Reconnecting')
  await tick()
  expect(screen.getByText('In sync · File unsaved')).toBeTruthy()
  expect(actions[2]).toEqual(actions[1])
  expect(remote.text).toBe('Final')
  await act(async () => { fireEvent.click(screen.getByText('Save shared text to file')) })
  expect(actions[3]).toEqual({ action: 'save', fileRevision, revision: '2' })
  expect(remote.unsaved).toBe(false)
})

it('compares a new saved file with the shared text even when the saved file is empty', async () => {
  vi.useFakeTimers()
  const alternate = { ...shared, revision: 'live', fileRevision: 'new', text: 'Shared work', unsaved: true, savedConflict: '' }
  const writes: SharedUpdate[] = []
  mount(async (path, options) => {
    if (path.includes('/documents/')) return Response.json(original)
    if (options.body) writes.push(JSON.parse(String(options.body)))
    return Response.json(writes.length ? { ...alternate, savedConflict: undefined, revision: 'resolved' } : alternate)
  })
  await tick()
  await act(async () => { fireEvent.click(screen.getByText('Edit together')) })
  expect(screen.getByLabelText<HTMLTextAreaElement>('Saved file').value).toBe('')
  expect(screen.getByLabelText<HTMLTextAreaElement>('Shared text').readOnly).toBe(true)
  expect(screen.queryByText('Save shared text to file')).toBeNull()
  await act(async () => { fireEvent.click(screen.getByText('Share this version')) })
  expect(writes).toEqual([{ action: 'resolve', revision: 'live', fileRevision: 'new', text: 'Shared work' }])
  expect(screen.getByText('Save shared text to file')).toBeTruthy()
})

it('requires confirmation to drop pending work and stops polling after leaving', async () => {
  vi.useFakeTimers()
  const confirm = vi.fn(() => false)
  vi.stubGlobal('confirm', confirm)
  let polls = 0
  let writes = 0
  mount(async (path, options) => {
    if (path.includes('/documents/')) return Response.json(original)
    if (options.body) {
      writes++
      return Response.json({ ...shared, revision: 'new', text: 'Other edit' }, { status: 409 })
    }
    polls++
    return polls === 1 ? Response.json(shared) : new Response(null, { status: 304 })
  })
  await tick()
  await act(async () => { fireEvent.click(screen.getByText('Edit together')) })
  fireEvent.change(screen.getByLabelText('Shared text'), { target: { value: 'é'.repeat(32769) } })
  expect(screen.getByRole('alert').textContent).toContain('64 KiB')
  await tick()
  expect(writes).toBe(0)
  expect(polls).toBe(2)
  fireEvent.change(screen.getByLabelText('Shared text'), { target: { value: 'Unconfirmed' } })
  fireEvent.click(screen.getByText('Back to private'))
  expect(confirm).toHaveBeenCalledOnce()
  await tick()
  fireEvent.click(screen.getByText('Use shared text'))
  expect(screen.getByDisplayValue('Unconfirmed')).toBeTruthy()
  confirm.mockReturnValue(true)
  fireEvent.click(screen.getByText('Use shared text'))
  expect(screen.queryByDisplayValue('Unconfirmed')).toBeNull()
  expect(screen.getByDisplayValue('Other edit')).toBeTruthy()
  await act(async () => { fireEvent.click(screen.getByText('Back to private')) })
  await tick()
  expect(polls).toBe(2)
  expect(writes).toBe(1)
})
