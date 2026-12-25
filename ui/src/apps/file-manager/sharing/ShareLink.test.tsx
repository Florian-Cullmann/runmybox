import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../../desktop/SessionToken'
import { Language } from '../../../i18n'
import Window from '../Window'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

async function open(policy?: string, language = 'en') {
  const calls: { path: string, body: object, token: string | null }[] = []
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    if (path === '/api/v1/shares') {
      return Response.json(['inbox'], { headers: policy ? { 'X-RunMyBox-Sharing': policy } : {} })
    }
    if (path === '/api/v1/shares/inbox/entries') return Response.json([
      { id: 'item', name: 'Field.txt', modified: '', size: 12, revision: 'v1', canRename: true },
      { id: 'sub', name: 'Folder', modified: '', directory: true, revision: 'v2' },
    ])
    if (init.method !== 'POST') return Response.json([])
    const body = JSON.parse(String(init.body))
    calls.push({ path, body, token: new Headers(init.headers).get('X-CSRF-Token') })
    if (path.endsWith('/review')) return Response.json({ token: 'approval', path: 'inbox / ' + (body.target.name || 'Folder'),
      mode: body.target.mode, expiresAt: '2026-03-01T10:00:00Z' })
    if (path.endsWith('/cancel')) return new Response(null, { status: 204 })
    return Response.json({ secret: 'mock-access' })
  })
  render(<Language value={language}><SessionToken value="bound"><Window /></SessionToken></Language>)
  fireEvent.doubleClick(await screen.findByRole('option', { name: 'inbox' }))
  return calls
}

const pick = (name: string) => fireEvent.click(screen.getByRole('option', { name }))
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
const password = 'sample link password'

it('hides sharing without authority and explains disabled sharing before collecting a password', async () => {
  await open()
  pick('Field.txt')
  expect(screen.queryByRole('button', { name: 'Share file' })).toBeNull()
  cleanup()
  const calls = await open('off')
  pick('Field.txt')
  click('Share file')
  expect(screen.getByRole('alert').textContent).toContain('Settings')
  expect(screen.queryByLabelText('Link password')).toBeNull()
  expect(calls).toEqual([])
})

it('binds one saved version, separates confirmation and shows the secret only once', async () => {
  const calls = await open('on')
  pick('Field.txt')
  click('Share file')
  fireEvent.change(screen.getByLabelText('Link password'), { target: { value: password } })
  fireEvent.change(screen.getByLabelText('Valid for'), { target: { value: '1' } })
  click('Review access')
  const review = await screen.findByRole('alertdialog')
  expect(review.textContent).toContain('inbox / Field.txt')
  expect(review.textContent).toContain('Download only')
  expect(document.activeElement?.textContent).toBe('Cancel')
  expect(screen.queryByLabelText('Link password')).toBeNull()
  expect(calls).toEqual([{ path: '/api/v1/links/review', token: 'bound',
    body: { target: { mode: 'read', share: 'inbox', id: 'item', name: 'Field.txt', revision: 'v1' }, minutes: 1, password } }])
  click('Create link')
  const field = await screen.findByRole<HTMLInputElement>('textbox', { name: 'Guest link' })
  expect(field.value).toBe(location.origin + '/guest#read.mock-access')
  expect(calls[1]).toEqual({ path: '/api/v1/links/confirm', token: 'bound', body: { token: 'approval' } })
  click('Close')
  expect(field.isConnected).toBe(false)
})

it('reviews only the selected destination and cancels in German with Escape', async () => {
  const calls = await open('on', 'de')
  pick('Folder')
  click('Upload-Link erstellen')
  fireEvent.change(screen.getByLabelText('Link-Passwort'), { target: { value: password } })
  click('Zugriff prüfen')
  const review = await screen.findByRole('alertdialog')
  expect(review.textContent).toContain('Nur Upload')
  expect(calls[0].body).toEqual({ target: { mode: 'upload', share: 'inbox', folder: 'sub' }, minutes: 60, password })
  fireEvent.keyDown(review, { key: 'Escape' })
  await waitFor(() => expect(review.isConnected).toBe(false))
  expect(calls[1]).toEqual({ path: '/api/v1/links/cancel', token: 'bound', body: { token: 'approval' } })
})
