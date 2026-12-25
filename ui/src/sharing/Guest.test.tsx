import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Guest, takeGuestLink } from './Guest'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  history.replaceState(null, '', '/')
})

it('clears the fragment, never attaches a desktop cookie, and hides rejected credentials and server errors', async () => {
  const secret = 'A'.repeat(26)
  history.replaceState(null, '', '/guest#read.' + secret)
  const fetch = vi.fn(async (_url: string, _init: RequestInit) => new Response('private failure', { status: 403 }))
  vi.stubGlobal('fetch', fetch)
  render(<Guest link={takeGuestLink()} />)
  expect(location.hash).toBe('')
  const password = screen.getByLabelText<HTMLInputElement>('Link password')
  fireEvent.change(password, { target: { value: 'test only' } })
  fireEvent.click(screen.getByRole('button', { name: 'Download file' }))
  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain('Check the link')
  expect(document.body.textContent).not.toContain('private failure')
  expect(password.value).toBe('')
  expect(fetch.mock.calls[0][0]).toBe('/api/v1/guest/read')
  expect(fetch.mock.calls[0][1]).toMatchObject({ method: 'POST', credentials: 'omit', redirect: 'error',
    body: JSON.stringify({ secret, password: 'test only' }) })
})

it('submits only one bounded file and no destination, in German', async () => {
  const fetch = vi.fn(async (_url: string, _init: RequestInit) => new Response(null, { status: 204 }))
  vi.stubGlobal('fetch', fetch)
  render(<Guest link={{ mode: 'upload', secret: 'test' }} />)
  fireEvent.change(screen.getByRole('combobox'), { target: { value: 'de' } })
  fireEvent.change(screen.getByLabelText('Link-Passwort'), { target: { value: 'test only' } })
  const file = screen.getByLabelText<HTMLInputElement>(/Datei bis/)
  const send = screen.getByRole('button', { name: 'Datei hochladen' })
  fireEvent.change(file, { target: { files: [new File([new Uint8Array(1024 * 1024 + 1)], 'Big.bin')] } })
  fireEvent.submit(send.closest('form')!)
  expect(screen.getByRole('alert').textContent).toContain('1 MiB')
  expect(fetch).not.toHaveBeenCalled()
  fireEvent.change(file, { target: { files: [new File([new Uint8Array([0, 255])], 'Small.bin')] } })
  fireEvent.submit(send.closest('form')!)
  await screen.findByText('Datei hochgeladen.')
  expect(fetch.mock.calls[0][0]).toBe('/api/v1/guest/upload')
  expect(JSON.parse(String(fetch.mock.calls[0][1].body))).toEqual({
    secret: 'test', password: 'test only', name: 'Small.bin', content: 'AP8=',
  })
})
