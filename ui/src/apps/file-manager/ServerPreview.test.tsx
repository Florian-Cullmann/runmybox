import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { FileManager } from './Window'
import { catalog } from './workspace'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const server = { share: 'inbox', folder: 'folder-id', revision: 'r1' }
const files = catalog([
  { id: 'home', name: 'Shares', modified: '', kind: 'folder' },
  { id: 'text', name: 'Field log.txt', parent: 'home', modified: '', kind: 'text', server },
  { id: 'audio', name: 'Tone.mp3', parent: 'home', modified: '', kind: 'audio', server },
  { id: 'other', name: 'Other.zip', parent: 'home', modified: '', kind: 'binary', server },
])

function open(pane: string, name: string) {
  const view = within(screen.getByRole('group', { name: pane }))
  fireEvent.doubleClick(view.getByRole('option', { name }))
}

it('rechecks the selected revision on each open and hides the old text on denial', async () => {
  const request = vi.fn().mockResolvedValueOnce(new Response('Authorized text'))
    .mockResolvedValueOnce(new Response('sensitive server detail', { status: 403 }))
  vi.stubGlobal('fetch', request)
  render(<FileManager catalog={files} server={{ token: 'bound', busy: false }} />)
  open('First pane', 'Field log.txt')
  await screen.findByText('Authorized text')
  open('First pane', 'Field log.txt')
  expect(screen.queryByText('Authorized text')).toBeNull()
  expect((await screen.findByRole('alert')).textContent).toContain('permission')
  expect(document.body.textContent).not.toContain('sensitive server detail')
  expect(request).toHaveBeenCalledTimes(2)
  for (const [url, init] of request.mock.calls) {
    expect(url).toBe('/api/v1/shares/inbox/entries/Field%20log.txt/content?folder=folder-id&revision=r1')
    expect(init.headers['X-CSRF-Token']).toBe('bound')
    expect(init.cache).toBe('no-store')
  }
})

it('cancels the old pane, ignores late bytes and releases the player on an unsupported selection', async () => {
  let finish!: (response: Response) => void
  const deferred = new Promise<Response>(resolve => { finish = resolve })
  const request = vi.fn().mockReturnValueOnce(deferred).mockResolvedValueOnce(new Response('ID3'))
  vi.stubGlobal('fetch', request)
  vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:preview')
  vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})
  render(<FileManager catalog={files} server={{ token: 'bound', busy: false }} />)
  fireEvent.click(screen.getByRole('button', { name: 'Split view' }))
  open('First pane', 'Field log.txt')
  open('Second pane', 'Tone.mp3')
  const preview = within(screen.getByRole('complementary', { name: 'Preview' }))
  await preview.findByLabelText('Tone.mp3')
  expect(request.mock.calls[0][1].signal.aborted).toBe(true)
  await act(async () => finish(new Response('Too late')))
  expect(preview.queryByText('Too late')).toBeNull()
  open('First pane', 'Other.zip')
  expect(preview.getByText(/Preview supports/)).toBeTruthy()
  expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:preview')
  expect(request).toHaveBeenCalledTimes(2)
})
