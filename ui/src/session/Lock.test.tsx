import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { registry } from '../desktop/registry'
import { AuthenticatedDesktop, ServerDesktop } from './ServerDesktop'
import { SignIn } from './SignIn'

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  document.body.hidden = false
  document.head.querySelector('meta[name=runmybox-unlock]')?.remove()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function server() {
  const request = vi.fn<typeof fetch>()
  vi.stubGlobal('fetch', request)
  const replace = vi.fn()
  const reload = vi.fn()
  vi.stubGlobal('location', { pathname: '/', search: '', replace, reload })
  return { request, replace, reload }
}

function deferredResponse() {
  let resolve!: (response: Response) => void
  const promise = new Promise<Response>(finish => { resolve = finish })
  return { promise, resolve }
}

function session() {
  return Response.json({ user: 'robin', csrf: 'sample', remainingMs: 1800000 })
}

function emptyLayout() {
  return Response.json({ version: 1, revision: 0, windows: [] })
}

it('hides both tabs immediately and locks without waiting for a stalled save', async () => {
  const { request, replace } = server()
  const save = deferredResponse()
  const lock = deferredResponse()
  request.mockResolvedValueOnce(session()).mockResolvedValueOnce(session())
    .mockResolvedValueOnce(emptyLayout()).mockResolvedValueOnce(emptyLayout())
    .mockReturnValueOnce(save.promise).mockReturnValueOnce(lock.promise)
  const confirm = vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true)
  vi.stubGlobal('confirm', confirm)
  render(<AuthenticatedDesktop apps={registry.apps} />)
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findAllByLabelText('Taskbar')
  fireEvent.click(screen.getAllByLabelText('Open Notes')[0])
  const input = await screen.findByLabelText('Note text')
  fireEvent.change(input, { target: { value: 'sample-private-draft' } })
  const button = screen.getAllByLabelText('Lock desktop')[0]
  fireEvent.click(button)
  expect(confirm).toHaveBeenCalledWith(expect.stringContaining('Unsaved edits'))
  expect(screen.getAllByLabelText('Taskbar')).toHaveLength(2)
  expect(request).toHaveBeenCalledTimes(5)
  fireEvent.click(button)
  await waitFor(() => expect(screen.queryAllByLabelText('Taskbar')).toHaveLength(0))
  expect(screen.queryByLabelText('Note text')).toBeNull()
  expect(document.body.innerHTML).not.toMatch(/robin|sample-private-draft/)
  expect(request.mock.calls[4][1]?.signal?.aborted).toBe(true)
  expect(request).toHaveBeenLastCalledWith('/api/v1/session/lock', expect.objectContaining({
    method: 'POST', headers: { 'X-CSRF-Token': 'sample' },
  }))
  expect(replace).not.toHaveBeenCalled()
  await act(async () => lock.resolve(new Response(null, { status: 204 })))
  await waitFor(() => expect(replace).toHaveBeenCalledTimes(2))
  expect(replace.mock.calls).toEqual([['/login'], ['/login']])
  await act(async () => save.resolve(new Response(null, { status: 204 })))
  expect(request).toHaveBeenCalledTimes(6)
  expect(Object.keys(sessionStorage)).toEqual(['language'])
})

it('allows retry without claiming a lock on network failure', async () => {
  const { request, replace } = server()
  request.mockResolvedValueOnce(session()).mockResolvedValueOnce(emptyLayout())
    .mockRejectedValueOnce(new Error('private detail')).mockResolvedValueOnce(new Response(null, { status: 401 }))
  vi.stubGlobal('confirm', () => true)
  render(<AuthenticatedDesktop apps={registry.apps} />)
  fireEvent.click(await screen.findByLabelText('Lock desktop'))
  expect((await screen.findByRole('alert')).textContent).toContain('Lock could not be confirmed')
  expect(replace).not.toHaveBeenCalled()
  expect(screen.queryByText('robin')).toBeNull()
  fireEvent.click(screen.getByText('Retry lock'))
  await waitFor(() => expect(replace).toHaveBeenCalledWith('/login'))
  expect(request.mock.calls.slice(-2).map(([url]) => url)).toEqual(['/api/v1/session/lock', '/api/v1/session/lock'])
})

it('checks for a missed lock after tab suspension even when an earlier read succeeds', async () => {
  const { request, replace } = server()
  const before = deferredResponse()
  const after = deferredResponse()
  request.mockResolvedValueOnce(session()).mockResolvedValueOnce(emptyLayout())
    .mockReturnValueOnce(before.promise).mockReturnValueOnce(after.promise)
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByLabelText('Taskbar')
  fireEvent.focus(window)
  const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
  fireEvent(document, new Event('visibilitychange'))
  expect(document.body.style.visibility).toBe('hidden')
  hidden.mockReturnValue(false)
  fireEvent(document, new Event('visibilitychange'))
  await act(async () => before.resolve(session()))
  expect(document.body.style.visibility).toBe('hidden')
  expect(request).toHaveBeenCalledTimes(4)
  await act(async () => after.resolve(new Response(null, { status: 401 })))
  expect(replace).toHaveBeenCalledWith('/login?expired')
  expect(screen.queryByText('robin')).toBeNull()
})

it('hides an active desktop before page caching and reloads without revealing the snapshot', async () => {
  const { request, reload } = server()
  request.mockResolvedValueOnce(session()).mockResolvedValueOnce(emptyLayout())
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByText('robin')
  fireEvent(window, new Event('pagehide'))
  expect(document.body.hidden).toBe(true)
  fireEvent(window, Object.assign(new Event('pageshow'), { persisted: true }))
  expect(document.body.hidden).toBe(true)
  expect(reload).toHaveBeenCalledOnce()
})

it('uses a password-only form after reload, clears errors safely and resumes through the server', async () => {
  const { request, replace } = server()
  location.pathname = '/login'
  const meta = document.createElement('meta')
  meta.name = 'runmybox-unlock'
  meta.content = 'lock-token'
  document.head.append(meta)
  request.mockResolvedValueOnce(new Response('private detail', { status: 401 })).mockResolvedValueOnce(session())
  render(<ServerDesktop apps={registry.apps} />)
  expect(screen.getByRole('heading').textContent).toBe('Desktop locked')
  expect(screen.queryByLabelText('Username')).toBeNull()
  expect(screen.queryByLabelText('Taskbar')).toBeNull()
  expect(request).not.toHaveBeenCalled()
  const input = screen.getByLabelText<HTMLInputElement>('Password')
  expect(document.activeElement).toBe(input)
  fireEvent.click(screen.getByLabelText('Show password'))
  fireEvent.change(input, { target: { value: 'sample' } })
  fireEvent.click(screen.getByLabelText('Unlock'))
  expect((await screen.findByRole('alert')).textContent).toContain('Could not unlock')
  expect(input.type).toBe('password')
  expect(input.value).toBe('')
  expect(request).toHaveBeenCalledWith('/api/v1/session/unlock', expect.objectContaining({
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': 'lock-token' },
    body: JSON.stringify({ password: 'sample' }),
  }))
  expect(replace).not.toHaveBeenCalled()
  expect(document.body.innerHTML).not.toMatch(/robin|private detail|lock-token/)
  expect(sessionStorage.length).toBe(0)
  fireEvent.change(input, { target: { value: 'sample' } })
  fireEvent.click(screen.getByLabelText('Unlock'))
  await waitFor(() => expect(replace).toHaveBeenCalledWith('/'))
  expect(input.value).toBe('')
  expect(screen.queryByLabelText('Taskbar')).toBeNull()
})

it('never loads a workspace when the locked session expired or was revoked', async () => {
  const { request, replace } = server()
  request.mockResolvedValueOnce(new Response(null, { status: 403 }))
  render(<SignIn token="sample" locked />)
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'sample' } })
  fireEvent.click(screen.getByLabelText('Unlock'))
  await screen.findByText('Reload')
  expect(screen.queryByLabelText('Password')).toBeNull()
  expect(replace).not.toHaveBeenCalled()
  expect(request).toHaveBeenCalledOnce()
})

it('can sign out directly from the lock screen in both tabs', async () => {
  const { request, replace } = server()
  request.mockResolvedValueOnce(new Response(null, { status: 204 }))
  render(<SignIn token="sample" locked />)
  render(<SignIn token="sample" locked />)
  fireEvent.click(screen.getAllByText('Sign out')[0])
  await waitFor(() => expect(replace).toHaveBeenCalledTimes(2))
  expect(replace.mock.calls).toEqual([['/login'], ['/login']])
  expect(request).toHaveBeenCalledWith('/api/v1/session', expect.objectContaining({
    method: 'DELETE', headers: { 'X-CSRF-Token': 'sample' },
  }))
})
