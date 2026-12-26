import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import ProcessViewer from './Window'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

it('only displays process IDs and known states, clearing them after withdrawal', async () => {
  vi.useFakeTimers()
  const request = vi.fn<typeof fetch>()
    .mockResolvedValueOnce(Response.json([{ pid: 12, state: 'sleeping', args: 'private' }]))
    .mockResolvedValueOnce(Response.json({ detail: 'private' }, { status: 403 }))
  vi.stubGlobal('fetch', request)
  await act(async () => { render(<SessionToken value="bound"><ProcessViewer /></SessionToken>) })
  expect(screen.getByText('Sleeping')).toBeTruthy()
  expect(screen.getByText('12')).toBeTruthy()
  expect(document.body.textContent).not.toContain('private')
  expect(request.mock.calls[0][1]?.headers).toEqual({ 'X-CSRF-Token': 'bound' })
  await act(async () => { await vi.advanceTimersByTimeAsync(2100) })
  expect(screen.getByText(/disabled/)).toBeTruthy()
  expect(screen.queryByText('12')).toBeNull()
  expect(document.body.textContent).not.toContain('private')
})

it('rejects invalid rows and can retry without a new window', async () => {
  const request = vi.fn<typeof fetch>()
    .mockResolvedValueOnce(Response.json([{ pid: 22, state: 'sensitive' }]))
    .mockResolvedValueOnce(Response.json([{ pid: 1, state: 'running' }]))
  vi.stubGlobal('fetch', request)
  render(<Language value="de"><SessionToken value="bound"><ProcessViewer /></SessionToken></Language>)
  await screen.findByText(/nicht geladen/)
  expect(document.body.textContent).not.toContain('sensitive')
  fireEvent.click(screen.getByText('Aktualisieren'))
  expect(await screen.findByText('Aktiv')).toBeTruthy()
})

it('never polls without a session', () => {
  const request = vi.fn()
  vi.stubGlobal('fetch', request)
  render(<ProcessViewer />)
  expect(request).not.toHaveBeenCalled()
})
