import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { WindowServices } from '../../desktop/app'
import { SessionToken } from '../../desktop/SessionToken'
import type { DocumentState, Draft, Update } from './api'
import { recover } from './recovery'
import Window from './Window'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const id = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'
const snapshot = { version: 1, data: id }
const saved = 'Saved text\n'
const fileRevision = 'base-file'
const original = { name: 'Field log.txt', saved, fileRevision, drafts: [] }

function mount(fetcher: (path: string, options: RequestInit) => Promise<Response>, restored = true) {
  vi.stubGlobal('fetch', vi.fn(fetcher))
  const services: WindowServices = {
    setTitle: vi.fn(), requestFocus: vi.fn(), requestClose: vi.fn(), onBeforeClose: vi.fn(), setMenu: vi.fn(), publishState: vi.fn(),
  }
  const view = render(<SessionToken value="request-token">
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
