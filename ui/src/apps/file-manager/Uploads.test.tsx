import { cleanup, createEvent, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { createHash } from 'node:crypto'
import { afterEach, expect, it, vi } from 'vitest'
import { FileManager } from './Window'
import type { UploadBatch } from './uploadClient'
import { catalog } from './workspace'

const route = '/api/v1/files/uploads/inbox'
const digest = (text: string) => createHash('sha256').update(text).digest('hex')

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function unfinished(changed = false): UploadBatch {
  return { id: 'existing', changed, discarded: false, files: [
    { name: 'Done.txt', size: 5, sha256: digest('first'), received: 5, done: true },
    { name: 'Pending.txt', size: 6, sha256: digest('abcdef'), received: 3, done: false },
  ] }
}

function desktop(initial?: UploadBatch, stall = false, uploadMiB?: number) {
  let pending = initial
  let interrupted = false
  const writes: { path: string, body: unknown }[] = []
  vi.stubGlobal('fetch', vi.fn(async (path: string, init: RequestInit) => {
    if (init.method === 'GET') return Response.json(pending ? [pending] : [])
    const body = JSON.parse(String(init.body))
    writes.push({ path, body })
    if (path === route) {
      pending = { id: body.id, changed: false, discarded: false,
        files: body.files.map((file: UploadBatch['files'][number]) => ({ ...file, received: 0, done: false })) }
      return Response.json(pending)
    }
    if (!pending) return new Response(null, { status: 404 })
    if (path.endsWith('/discard')) {
      const discarded = { ...pending, discarded: true }
      pending = undefined
      return Response.json(discarded)
    }
    if (stall && body.offset > 0) {
      return new Promise<Response>((_resolve, reject) => {
        init.signal?.addEventListener('abort', () => {
          interrupted = true
          reject(init.signal?.reason)
        }, { once: true })
      })
    }
    const file = pending.files[body.index]
    file.received += atob(body.content).length
    file.done = file.received === file.size
    const result = pending
    if (pending.files.every(item => item.done)) pending = undefined
    return Response.json(result)
  }))
  const reopen = () => render(<FileManager catalog={catalog([
    { id: 'home', name: 'Inbox', modified: '', kind: 'folder', server: { share: 'inbox', uploadMiB } },
  ])} server={{ token: 'bound', busy: false }} />)
  const view = reopen()
  const choose = (...files: File[]) => fireEvent.change(view.container.querySelector('input[type=file]')!, { target: { files } })
  return { writes, choose, reopen, close: view.unmount, interrupted: () => interrupted }
}

it('asks before resuming and waits for the matching original before sending the remaining bytes', async () => {
  const { writes, choose } = desktop(unfinished())
  await screen.findByText('Unfinished upload')
  expect(writes).toEqual([])
  function confirm() {
    fireEvent.click(screen.getByRole('button', { name: 'Resume…' }))
    const dialog = within(screen.getByRole('dialog', { name: 'Resume this upload?' }))
    expect(dialog.getByText('Select the original files that are still unfinished.')).toBeTruthy()
    fireEvent.click(dialog.getByRole('button', { name: 'Choose files to resume' }))
  }
  confirm()
  choose(new File(['xxxxxx'], 'Pending.txt'))
  await screen.findByText(/selected files differ/)
  expect(writes).toEqual([])
  confirm()
  choose(new File(['abcdef'], 'Pending.txt'))
  await screen.findByText('Upload complete.')
  expect(writes).toEqual([{ path: route + '/existing/chunks', body: { index: 1, offset: 3, content: 'ZGVm' } }])
})

it('surfaces a changed destination and lets the user discard only the remainder', async () => {
  const { writes } = desktop(unfinished(true))
  await screen.findByText(/The destination changed/)
  expect(screen.queryByRole('button', { name: 'Resume…' })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Discard remainder' }))
  await screen.findByText('The remaining upload was discarded.')
  expect(writes).toEqual([{ path: route + '/existing/discard', body: {} }])
})

it('uploads a file dropped into the open pane and publishes through the chunk endpoint', async () => {
  const { writes } = desktop()
  const pane = screen.getByRole('group', { name: 'First pane' })
  const file = new File(['report'], 'Report.txt')
  const dataTransfer = { types: ['Files'], files: [file], dropEffect: 'none' }
  const hover = createEvent.dragOver(pane, { dataTransfer })
  fireEvent(pane, hover)
  expect(hover.defaultPrevented).toBe(true)
  fireEvent.drop(pane, { dataTransfer })
  await screen.findByText('Upload complete.')
  expect(writes).toEqual([
    { path: route, body: { id: expect.any(String), files: [{ name: 'Report.txt', size: 6, sha256: digest('report') }] } },
    { path: expect.stringMatching(/^\/api\/v1\/files\/uploads\/inbox\/[^/]+\/chunks$/),
      body: { index: 0, offset: 0, content: 'cmVwb3J0' } },
  ])
})

it('aborts the outstanding request when the pane closes and still asks after reopening', async () => {
  const { writes, choose, close, reopen, interrupted } = desktop(undefined, true)
  fireEvent.click(screen.getByRole('button', { name: 'Upload files' }))
  choose(new File(['x'.repeat(65537)], 'Long.txt'))
  await waitFor(() => expect(writes).toHaveLength(3))
  close()
  expect(interrupted()).toBe(true)
  reopen()
  await screen.findByText('Unfinished upload')
  expect(screen.getByRole('button', { name: 'Resume…' })).toBeTruthy()
  expect(writes).toHaveLength(3)
})

it('accepts larger files in a registered LAN share and keeps the original guest limit', async () => {
  const file = new File([new Uint8Array(1024 * 1024 + 1)], 'From LAN.bin')
  const normal = desktop()
  normal.choose(file)
  await screen.findByText(/at most 1 MiB/)
  expect(normal.writes).toEqual([])
  normal.close()
  const lan = desktop(undefined, false, 8)
  lan.choose(file)
  await screen.findByText('Upload complete.')
  expect(lan.writes).toHaveLength(18)
  lan.choose(new File([new Uint8Array(8 * 1024 * 1024 + 1)], 'Too large.bin'))
  await screen.findByText(/at most 8 MiB/)
  expect(lan.writes).toHaveLength(18)
})
