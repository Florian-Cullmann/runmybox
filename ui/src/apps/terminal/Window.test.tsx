import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import Terminal from './Window'

const ref = 'D'.repeat(26)
const path = '/api/v1/operator/terminal'
const denied = () => Response.json({ detail: 'private error' }, { status: 403 })

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function show(...responses: Response[]) {
  const request = vi.fn<typeof fetch>()
  for (const response of responses) request.mockResolvedValueOnce(response)
  vi.stubGlobal('fetch', request)
  const view = render(<SessionToken value="test"><Terminal /></SessionToken>)
  expect(request).not.toHaveBeenCalled()
  fireEvent.click(screen.getByText('Open terminal'))
  return { request, view }
}

it('only sends fixed actions after an explicit open, then closes the matching reference', async () => {
  const { request, view } = show(Response.json(ref), Response.json({ output: '/samples' }), new Response(null, { status: 204 }))
  const field = await screen.findByLabelText('Command')
  fireEvent.change(field, { target: { value: 'sample input' } })
  fireEvent.submit(field.closest('form')!)
  expect(await screen.findByRole('alert')).toBeTruthy()
  expect(request).toHaveBeenCalledTimes(1)
  fireEvent.click(screen.getByText('pwd'))
  await screen.findByText('/samples')
  expect(JSON.parse(String(request.mock.calls[1][1]?.body))).toEqual({ id: ref, action: 'location' })
  expect(request.mock.calls[1][1]?.headers).toMatchObject({ 'X-CSRF-Token': 'test' })
  expect(document.body.textContent).not.toContain(ref)
  view.unmount()
  expect(request.mock.calls[2][0]).toBe(path + '/close')
  expect(request.mock.calls[2][1]?.body).toBe(JSON.stringify(ref))
})

it('erases output on revocation without waiting for user input', async () => {
  vi.useFakeTimers()
  const session = show(Response.json(ref), Response.json({ output: '/samples' }), denied(), denied())
  await act(async () => {})
  await act(async () => { fireEvent.click(screen.getByText('pwd')) })
  expect(screen.getByText('/samples')).toBeTruthy()
  await act(async () => { await vi.advanceTimersByTimeAsync(2100) })
  expect(session.request.mock.calls[2][0]).toBe(path + '/continue')
  expect(screen.getByText(/no terminal access/)).toBeTruthy()
  expect(screen.queryByText('/samples')).toBeNull()
  expect(document.body.textContent).not.toContain('private error')
})

it('stops a late open after the window has closed', async () => {
  let reply!: (result: Response) => void
  const request = vi.fn<typeof fetch>().mockImplementationOnce(() => new Promise(resolve => { reply = resolve }))
    .mockResolvedValueOnce(new Response(null, { status: 204 }))
  vi.stubGlobal('fetch', request)
  const view = render(<SessionToken value="test"><Terminal /></SessionToken>)
  fireEvent.click(screen.getByText('Open terminal'))
  view.unmount()
  await act(async () => { reply(Response.json(ref)) })
  expect(request.mock.calls[1][0]).toBe(path + '/close')
})

it('rejects control sequences without rendering or restoring the response', async () => {
  show(Response.json(ref), Response.json({ output: 'unsafe\u001b' }), denied())
  await screen.findByLabelText('Command')
  fireEvent.click(screen.getByText('ls'))
  await screen.findByText(/Terminal unavailable/)
  expect(document.body.textContent).not.toContain('unsafe')
})

it('does not make a request for a signed-out window', () => {
  const request = vi.fn()
  vi.stubGlobal('fetch', request)
  render(<Language value="de"><Terminal /></Language>)
  expect(screen.getByText('Terminal öffnen').hasAttribute('disabled')).toBe(true)
  expect(request).not.toHaveBeenCalled()
})
