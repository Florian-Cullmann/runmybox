import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { registry } from '../desktop/registry'
import { AuthenticatedDesktop } from './ServerDesktop'
import { SignIn } from './SignIn'

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function mockServer() {
  const request = vi.fn<typeof fetch>()
  vi.stubGlobal('fetch', request)
  return request
}

function session() {
  return Response.json({ user: 'robin', csrf: 'session-token', remainingMs: 1800000 })
}

function emptyLayout() {
  return Response.json({ version: 1, revision: 0, windows: [] })
}

function submit() {
  fireEvent.change(screen.getByLabelText('Username'), { target: { value: 'robin' } })
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'sample' } })
  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
}

it('updates the clock and localized date at midnight without losing sign-in input', () => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date(2026, 11, 24, 23, 59, 59))
  render(<SignIn token="login-token" />)
  const username = screen.getByLabelText('Username')
  expect(document.activeElement).toBe(username)
  expect(screen.getByText('Thursday, December 24')).toBeTruthy()
  expect(screen.getByText('23:59')).toBeTruthy()
  fireEvent.change(username, { target: { value: 'sample' } })
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  act(() => vi.advanceTimersByTime(1000))
  expect(screen.getByText('Freitag, 25. Dezember')).toBeTruthy()
  expect(screen.getByText('00:00')).toBeTruthy()
  expect(screen.getByLabelText<HTMLInputElement>('Benutzername').value).toBe('sample')
  expect(screen.getByRole('button', { name: 'Anmelden' }).getAttribute('type')).toBe('submit')
})

it('uses the pre-login token and clears a revealed password after a generic failure', async () => {
  const request = mockServer().mockResolvedValueOnce(new Response('private detail', { status: 401 }))
  render(<SignIn token="login-token" />)
  fireEvent.click(screen.getByLabelText('Show password'))
  submit()
  expect((await screen.findByRole('alert')).textContent).toBe('Sign-in failed. Check your username and password.')
  expect(request).toHaveBeenCalledWith('/api/v1/session', expect.objectContaining({
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': 'login-token' },
    body: JSON.stringify({ username: 'robin', password: 'sample' }),
  }))
  const password = screen.getByLabelText<HTMLInputElement>('Password')
  expect(password.value).toBe('')
  expect(password.type).toBe('password')
  expect(document.activeElement).toBe(password)
  expect(sessionStorage.length).toBe(0)
})

it('offers a fresh page for a stale token and translates the recovery action', async () => {
  mockServer().mockResolvedValueOnce(new Response(null, { status: 403 }))
  render(<SignIn token="stale" issue="expired" />)
  expect(screen.getByRole('alert').textContent).toContain('session ended')
  submit()
  await screen.findByText('Reload')
  expect(screen.queryByLabelText('Password')).toBeNull()
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  expect(screen.getByRole('alert').textContent).toContain('abgelaufen')
  expect(screen.getByRole('button', { name: 'Neu laden' })).toBeTruthy()
})

it('explains throttling and lets the user retry', async () => {
  mockServer().mockResolvedValueOnce(new Response(null, { status: 429 }))
  render(<SignIn token="login-token" />)
  submit()
  expect((await screen.findByRole('alert')).textContent).toContain('Wait a minute')
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Sign in' }).disabled).toBe(false)
})

it('keeps the desktop hidden when permission is denied or validation fails', async () => {
  const request = mockServer().mockResolvedValueOnce(new Response(null, { status: 403 }))
  const first = render(<AuthenticatedDesktop apps={registry.apps} />)
  expect(screen.queryByLabelText('Taskbar')).toBeNull()
  expect((await screen.findByRole('alert')).textContent).toContain('cannot open')
  first.unmount()
  request.mockRejectedValueOnce(new Error('private detail'))
  render(<AuthenticatedDesktop apps={registry.apps} />)
  expect((await screen.findByRole('alert')).textContent).toContain('server is unavailable')
  expect(screen.queryByLabelText('Taskbar')).toBeNull()
})

it('only renews on user activity and rechecks access on focus', async () => {
  const clock = vi.spyOn(performance, 'now').mockReturnValue(0)
  const request = mockServer().mockResolvedValueOnce(session()).mockResolvedValueOnce(emptyLayout())
    .mockResolvedValueOnce(session())
    .mockResolvedValueOnce(new Response(null, { status: 403 }))
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByLabelText('Taskbar')
  fireEvent.keyDown(window, { key: 'Tab' })
  expect(request).toHaveBeenCalledTimes(2)
  clock.mockReturnValue(61000)
  fireEvent.pointerDown(window)
  await waitFor(() => expect(request).toHaveBeenCalledWith('/api/v1/session/activity', expect.objectContaining({
    method: 'POST', headers: { 'X-CSRF-Token': 'session-token' },
  })))
  fireEvent.focus(window)
  await screen.findByRole('alert')
  expect(request).toHaveBeenLastCalledWith('/api/v1/session', expect.objectContaining({ method: 'GET' }))
  expect(screen.queryByLabelText('Taskbar')).toBeNull()
})

it('honors cancellation and offers a retry without claiming sign-out on network failure', async () => {
  const request = mockServer().mockResolvedValueOnce(session()).mockResolvedValueOnce(emptyLayout()).mockRejectedValue(new Error('offline'))
  const confirm = vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true)
  vi.stubGlobal('confirm', confirm)
  render(<AuthenticatedDesktop apps={registry.apps} />)
  const button = await screen.findByLabelText('Sign out')
  fireEvent.click(button)
  expect(request).toHaveBeenCalledTimes(2)
  fireEvent.click(button)
  expect((await screen.findByRole('alert')).textContent).toContain('could not be confirmed')
  expect(screen.queryByLabelText('Taskbar')).toBeNull()
  fireEvent.click(screen.getByText('Retry sign-out'))
  expect(confirm).toHaveBeenCalledTimes(2)
  await waitFor(() => expect(request).toHaveBeenCalledTimes(4))
  expect(request).toHaveBeenLastCalledWith('/api/v1/session', expect.objectContaining({
    method: 'DELETE', headers: { 'X-CSRF-Token': 'session-token' },
  }))
})

it('uses the setup code only for the first claim and clears both secrets on failure', async () => {
  const request = mockServer().mockResolvedValueOnce(new Response(null, { status: 401 }))
  render(<SignIn token="setup-token" setup />)
  const code = screen.getByLabelText<HTMLInputElement>('One-time code')
  const password = screen.getByLabelText<HTMLInputElement>('Password')
  expect(document.activeElement).toBe(code)
  expect(password.autocomplete).toBe('new-password')
  fireEvent.change(code, { target: { value: 'sample-code' } })
  fireEvent.change(screen.getByLabelText('Username'), { target: { value: 'admin' } })
  fireEvent.change(password, { target: { value: 'test-password-only' } })
  fireEvent.click(screen.getByRole('button', { name: 'Create administrator' }))
  expect((await screen.findByRole('alert')).textContent).toContain('code did not match')
  expect(request).toHaveBeenCalledWith('/api/v1/session/setup', expect.objectContaining({
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': 'setup-token' },
    body: JSON.stringify({ username: 'admin', password: 'test-password-only', code: 'sample-code' }),
  }))
  expect(code.value).toBe('')
  expect(password.value).toBe('')
  expect(sessionStorage.length).toBe(0)
})

it.each([409, 410])('retires the setup form on status %i', async status => {
  mockServer().mockResolvedValueOnce(new Response(null, { status }))
  render(<SignIn token="setup-token" setup />)
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  fireEvent.change(screen.getByLabelText('Einmalcode'), { target: { value: 'sample-code' } })
  fireEvent.change(screen.getByLabelText('Benutzername'), { target: { value: 'admin' } })
  fireEvent.change(screen.getByLabelText('Passwort'), { target: { value: 'test-password-only' } })
  fireEvent.click(screen.getByRole('button', { name: 'Admin-Konto erstellen' }))
  await screen.findByRole('button', { name: 'Neu laden' })
  expect(screen.queryByLabelText('Einmalcode')).toBeNull()
  expect(screen.getByRole('alert').textContent).toContain(status === 409 ? 'beendet' : 'abgelaufen')
})
