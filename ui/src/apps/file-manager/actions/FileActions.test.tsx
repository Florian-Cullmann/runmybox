import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../../desktop/SessionToken'
import { Language } from '../../../i18n'
import Window from '../Window'
import { actionMessages } from './FileActions'
import german from './locales/de.json'
import english from './locales/en.json'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function desktop(undo = '', language = 'en') {
  const state = { undo, status: 204 }
  const writes: unknown[] = []
  const meta = { size: 15, modified: '2026-03-01T10:00:00Z' }
  const request = vi.fn(async (url: string, init: RequestInit) => {
    if (url === '/api/v1/shares') {
      return Response.json(['inbox'], { headers: { 'X-RunMyBox-Undo': state.undo } })
    }
    if (url === '/api/v1/shares/inbox/entries') return Response.json([
      { ...meta, name: 'Documents', id: 'folder-id', directory: true, revision: 'd1' },
      { ...meta, name: 'Fixed.txt', id: 'fixed', revision: 'v1', canRename: false },
      { ...meta, name: 'Trip.ZIP', id: 'zip', revision: 'z1', canRename: true },
      { ...meta, name: 'Field.txt', id: 'field', revision: 'f1', canRename: true },
    ])
    if (init.method === 'POST') {
      const body = JSON.parse(String(init.body))
      const path = url.replace('/api/v1/files/', '')
      writes.push({ path, body, csrf: new Headers(init.headers).get('X-CSRF-Token') })
      if (path === 'delete/review') {
        return Response.json({ token: 'confirmation', path: 'inbox / Field.txt', shared: true })
      }
      if (path === 'undo') state.undo = ''
      return new Response(null, { status: state.status })
    }
    return Response.json([])
  })
  vi.stubGlobal('fetch', request)
  render(<Language value={language}><SessionToken value="bound"><Window /></SessionToken></Language>)
  return { writes, state }
}

const button = (name: string) => screen.getByRole('button', { name }) as HTMLButtonElement
const pick = (name: string) => fireEvent.click(screen.getByRole('option', { name }))
const open = async () => fireEvent.doubleClick(await screen.findByRole('option', { name: 'inbox' }))

it('creates a ZIP of the selected revisions and extracts to a new folder without merging', async () => {
  const { writes, state } = desktop()
  await open()
  expect(button('Create ZIP').disabled).toBe(true)
  pick('Documents')
  expect(button('Delete file').disabled).toBe(true)
  fireEvent.click(button('Create ZIP'))
  const dialog = within(screen.getByRole('dialog'))
  expect((dialog.getByRole('textbox') as HTMLInputElement).value).toBe('Documents.zip')
  fireEvent.click(dialog.getByRole('button', { name: 'Create ZIP' }))
  await screen.findByText('ZIP created.')
  expect(writes).toEqual([{ path: 'archive', csrf: 'bound', body: {
    mode: 'create', location: { share: 'inbox' }, name: 'Documents.zip', items: [{ name: 'Documents', revision: 'd1' }],
  } }])
  state.status = 409
  pick('Trip.ZIP')
  fireEvent.click(button('Extract ZIP'))
  const extract = within(screen.getByRole('dialog'))
  fireEvent.change(extract.getByRole('textbox'), { target: { value: 'Documents' } })
  fireEvent.click(extract.getByRole('button', { name: 'Extract ZIP' }))
  expect((await screen.findByRole('alert')).textContent).toContain('Nothing was overwritten.')
  expect(writes[1]).toEqual({ path: 'archive', csrf: 'bound', body: {
    mode: 'extract', location: { share: 'inbox' }, name: 'Documents', items: [{ name: 'Trip.ZIP', revision: 'z1' }],
  } })
  expect(screen.queryByRole('button', { name: /Undo/ })).toBeNull()
})

it('only offers the server’s current action and refreshes after a stale move is refused', async () => {
  const { state, writes } = desktop('move reviewed')
  state.status = 409
  await open()
  expect(screen.queryByRole('button', { name: 'Undo rename' })).toBeNull()
  fireEvent.click(button('Undo move'))
  expect((await screen.findByRole('alert')).textContent).toContain('Can’t undo')
  expect(writes).toEqual([{ path: 'undo', csrf: 'bound', body: { token: 'reviewed' } }])
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Undo move' })).toBeNull())
})

it('requires a separate decision for one eligible file and cancels by default or Escape', async () => {
  const { writes, state } = desktop()
  await open()
  pick('Fixed.txt')
  expect(button('Delete file').disabled).toBe(true)
  pick('Field.txt')
  fireEvent.click(button('Delete file'))
  const review = await screen.findByRole('alertdialog')
  expect(review.textContent).toContain('inbox / Field.txt')
  expect(review.textContent).toContain('Everyone with access')
  expect(document.activeElement).toBe(button('Cancel'))
  expect(writes).toEqual([{ path: 'delete/review', csrf: 'bound', body: {
    share: 'inbox', id: 'field', name: 'Field.txt', revision: 'f1',
  } }])
  fireEvent.keyDown(button('Cancel'), { key: 'Escape' })
  await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
  expect(writes[1]).toEqual({ path: 'delete/cancel', csrf: 'bound', body: { token: 'confirmation' } })
  expect(screen.getByRole('option', { name: 'Field.txt' })).toBeTruthy()
  state.status = 409
  fireEvent.click(button('Delete file'))
  await screen.findByRole('alertdialog')
  fireEvent.click(button('Delete permanently'))
  expect(writes[3]).toEqual({ path: 'delete/confirm', csrf: 'bound', body: { token: 'confirmation' } })
  expect((await screen.findByRole('alert')).textContent).toContain('Can’t delete')
  expect(screen.queryByText('File permanently deleted.')).toBeNull()
})

it('uses the German action bundle and completes an eligible rename undo', async () => {
  expect(Object.keys(german).sort()).toEqual(Object.keys(english).sort())
  expect(actionMessages.get('de')).toEqual(german)
  desktop('rename last', 'de')
  await open()
  fireEvent.click(button('Umbenennen rückgängig machen'))
  await screen.findByText('Aktion rückgängig gemacht.')
})
