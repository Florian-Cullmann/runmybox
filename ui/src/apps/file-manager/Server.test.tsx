import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SessionToken } from '../../desktop/SessionToken'
import { PhoneView } from '../../desktop/phone/view'
import Window from './Window'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function desktop(phone = false, mounted = false) {
  const state = {
    shares: mounted ? ['robin', 'inbox', 'transfers'] : ['robin', 'inbox'],
    file: 'Field log.txt',
    canRename: true,
    folderStatus: 200,
    renameStatus: 200,
    extraFile: false,
    transferConflicts: [] as string[],
  }
  const writes: unknown[] = []
  const reads: string[] = []
  const meta = { size: 12, modified: '2026-01-03T02:01:00Z' }
  const folder = { ...meta, name: 'Documents', id: 'docs-id', directory: true, revision: 'dir-v1' }
  const request = vi.fn(async (path: string, init: RequestInit) => {
    const fail = (status: number) => new Response('/private/path', { status })
    if (init.method === 'POST') {
      const body = JSON.parse(String(init.body))
      writes.push({ path, body })
      if (path === '/api/v1/files/transfer') {
        const conflicts = state.transferConflicts.filter(name => body.items.some((item: { name: string, keepBoth: boolean }) =>
          item.name === name && !item.keepBoth))
        return conflicts.length ? Response.json({ conflicts }, { status: 409 }) : new Response(null, { status: 204 })
      }
      if (state.renameStatus !== 200) return fail(state.renameStatus)
      state.file = body.newName
      return Response.json({})
    }
    reads.push(path)
    if (path.startsWith('/api/v1/files/uploads/')) return Response.json([])
    switch (path) {
      case '/api/v1/shares': return Response.json(state.shares)
      case '/api/v1/shares/robin/entries': return Response.json([folder], { headers: { 'X-RunMyBox-Drive': 'primary' } })
      case '/api/v1/shares/transfers/entries': return Response.json([], { headers: { 'X-RunMyBox-Drive': 'transfers' } })
      case '/api/v1/shares/inbox/entries':
        return Response.json([{ ...meta, name: 'Read me.txt', id: 'note', canRename: false }])
      case '/api/v1/shares/robin/entries?folder=docs-id':
        if (state.folderStatus !== 200) return fail(state.folderStatus)
        return Response.json([
          { ...folder, name: 'Empty', id: 'empty-id' },
          ...(state.file ? [{ ...meta, name: state.file, id: 'file', revision: 'v1', canRename: state.canRename }] : []),
          ...(state.extraFile ? [{ ...meta, name: 'Report.txt', id: 'report', revision: 'r1', canRename: true }] : []),
        ])
      case '/api/v1/shares/robin/entries?folder=empty-id': return Response.json([])
      case '/api/v1/shares/robin/entries/Field%20log.txt/content?folder=docs-id&revision=v1':
      case '/api/v1/shares/robin/entries/New.txt/content?folder=docs-id&revision=v1':
        return new Response('Signed-in preview')
      default: return fail(404)
    }
  })
  vi.stubGlobal('fetch', request)
  const ui = render(<SessionToken value="bound"><PhoneView value={phone}><Window /></PhoneView></SessionToken>)
  const view = within(ui.container)
  const open = async (name: string) => {
    const option = await view.findByRole('option', { name })
    return phone ? fireEvent.click(option) : fireEvent.doubleClick(option)
  }
  const click = (name: string) => fireEvent.click(view.getByRole('button', { name }))
  const documents = async () => { await open('robin'); await open('Documents') }
  return { state, reads, writes, request, view, open, click, documents }
}

it('resolves each duplicate in a keyboard copy pasted through the context menu', async () => {
  const { documents, open, view, state, writes } = desktop()
  state.extraFile = true
  state.transferConflicts = ['Field log.txt', 'Report.txt']
  await documents()
  const first = view.getByRole('option', { name: 'Field log.txt' })
  const second = view.getByRole('option', { name: 'Report.txt' })
  fireEvent.click(first)
  fireEvent.click(second, { metaKey: true })
  fireEvent.keyDown(second, { key: 'c', metaKey: true })
  await open('Empty')
  fireEvent.contextMenu(view.getByRole('listbox', { name: 'Empty' }))
  fireEvent.click(screen.getByRole('menuitem', { name: /Paste as copy/ }))
  const dialog = within(await view.findByRole('dialog', { name: 'File names already in use' }))
  fireEvent.change(dialog.getByRole('combobox', { name: 'Report.txt' }), { target: { value: 'skip' } })
  fireEvent.click(dialog.getByRole('button', { name: 'Copy here' }))
  await view.findByText('Items copied.')
  expect(writes).toEqual([
    { path: '/api/v1/files/transfer', body: {
      mode: 'copy', source: { share: 'robin', folder: 'docs-id' }, destination: { share: 'robin', folder: 'empty-id' },
      items: [{ name: 'Field log.txt', revision: 'v1', keepBoth: false }, { name: 'Report.txt', revision: 'r1', keepBoth: false }],
    } },
    { path: '/api/v1/files/transfer', body: {
      mode: 'copy', source: { share: 'robin', folder: 'docs-id' }, destination: { share: 'robin', folder: 'empty-id' },
      items: [{ name: 'Field log.txt', revision: 'v1', keepBoth: true }],
    } },
  ])
})

it('uses the displayed drag action and the selected file revision for a server move', async () => {
  const { documents, view, writes } = desktop()
  await documents()
  const folder = view.getByRole('option', { name: 'Empty' })
  const file = view.getByRole('option', { name: 'Field log.txt' })
  const hit = vi.spyOn(document, 'elementFromPoint').mockReturnValue(folder)
  try {
    const pointer = { pointerId: 7, button: 0, isPrimary: true, clientX: 30, clientY: 40 }
    fireEvent.pointerDown(file, pointer)
    fireEvent.pointerMove(file, { ...pointer, clientX: 90 })
    expect(screen.getByText('Move here')).toBeTruthy()
    fireEvent.pointerUp(file, { ...pointer, clientX: 90 })
    await view.findByText('Items moved.')
    expect(writes).toEqual([{ path: '/api/v1/files/transfer', body: {
      mode: 'move', source: { share: 'robin', folder: 'docs-id' }, destination: { share: 'robin', folder: 'empty-id' },
      items: [{ name: 'Field log.txt', revision: 'v1', keepBoth: false }],
    } }])
  } finally {
    hit.mockRestore()
  }
})

it('copies a folder by dragging across drives and moves it with explicit cut and paste', async () => {
  const { open, click, view, writes } = desktop(false, true)
  await open('robin')
  click('Split view')
  const left = within(view.getByRole('group', { name: 'First pane' }))
  const rightPane = view.getByRole('group', { name: 'Second pane' })
  const right = within(rightPane)
  fireEvent.click(right.getByRole('button', { name: 'robin' }))
  click('Up')
  await open('transfers')

  const folder = left.getByRole('option', { name: 'Documents' })
  const hit = vi.spyOn(document, 'elementFromPoint').mockReturnValue(rightPane)
  try {
    const pointer = { pointerId: 7, button: 0, isPrimary: true, clientX: 30, clientY: 40 }
    fireEvent.pointerDown(folder, pointer)
    fireEvent.pointerMove(folder, { ...pointer, clientX: 90 })
    expect(screen.getByText('Copy here')).toBeTruthy()
    fireEvent.pointerUp(folder, { ...pointer, clientX: 90 })
    await view.findByText('Items copied.')
  } finally {
    hit.mockRestore()
  }
  fireEvent.click(folder)
  fireEvent.keyDown(folder, { key: 'x', metaKey: true })
  fireEvent.keyDown(rightPane, { key: 'v', metaKey: true })
  await view.findByText('Items moved.')
  expect(writes).toEqual(['copy', 'move'].map(mode => ({ path: '/api/v1/files/transfer', body: {
    mode, source: { share: 'robin' }, destination: { share: 'transfers' },
    items: [{ name: 'Documents', revision: 'dir-v1', keepBoth: false }],
  } })))
})

function submit(name: string) {
  const dialog = screen.getByRole('dialog', { name: 'Rename file' })
  fireEvent.change(within(dialog).getByRole('textbox'), { target: { value: name } })
  fireEvent.submit(dialog)
}

it('previews and renames by tap, then drops the preview when a folder becomes inaccessible', async () => {
  const { documents, open, view, click, state, writes, reads } = desktop(true)
  await documents()
  await open(state.file)
  await view.findByText('Signed-in preview')
  click('Rename')
  click('Cancel')
  expect(writes).toHaveLength(0)
  click('Rename')
  const dialog = within(view.getByRole('dialog'))
  fireEvent.change(dialog.getByRole('textbox'), { target: { value: 'New.txt' } })
  fireEvent.click(dialog.getByRole('button', { name: 'Rename' }))
  await view.findByText('File renamed.')
  await waitFor(() => expect(reads).toContain('/api/v1/shares/robin/entries/New.txt/content?folder=docs-id&revision=v1'))
  expect(writes).toEqual([{ path: '/api/v1/files/rename?folder=docs-id',
    body: { share: 'robin', revision: 'v1', name: 'Field log.txt', newName: 'New.txt' } }])
  state.folderStatus = 403
  click('Refresh')
  expect((await view.findByRole('alert')).textContent).toMatch(/permission/)
  expect(view.queryByText('Signed-in preview')).toBeNull()
  expect(view.queryByText('New.txt')).toBeNull()
  expect(view.queryByRole('button', { name: 'Rename' })).toBeNull()
})

it('does not offer a write for a read-only file in the phone preview', async () => {
  const { open, view, writes, click } = desktop(true)
  await open('inbox')
  await open('Read me.txt')
  const rename = view.getByRole('button', { name: 'Rename' }) as HTMLButtonElement
  expect(rename.disabled).toBe(true)
  fireEvent.click(rename)
  expect(view.queryByRole('dialog')).toBeNull()
  click('Back')
  expect(view.getByRole('option', { name: 'Read me.txt' })).toBeTruthy()
  expect(writes).toHaveLength(0)
})

it('dismisses an open rename on loss of write permission even when the file revision is unchanged', async () => {
  const { documents, open, view, click, state, writes } = desktop(true)
  await documents()
  await open(state.file)
  click('Rename')
  expect(view.getByRole('dialog')).toBeTruthy()
  state.canRename = false
  fireEvent.focus(window)
  expect((await view.findByRole('alert')).textContent).toMatch(/permission/)
  expect(view.queryByRole('dialog')).toBeNull()
  expect((view.getByRole('button', { name: 'Rename' }) as HTMLButtonElement).disabled).toBe(true)
  expect(writes).toHaveLength(0)
})

it('loads only authenticated metadata, then requests the selected revision for preview', async () => {
  const { documents, open, view, reads, request, click } = desktop()
  await documents()
  expect(view.queryByText('Sample data')).toBeNull()
  expect((view.getByRole('button', { name: 'Paste' }) as HTMLButtonElement).disabled).toBe(true)
  expect(reads.some(path => path.includes('/content'))).toBe(false)
  await open('Field log.txt')
  await view.findByText('Signed-in preview')
  await open('Empty')
  expect(view.getByText('This folder is empty.')).toBeTruthy()
  expect(view.queryByText('Signed-in preview')).toBeNull()
  click('Back')
  expect(view.getByRole('option', { name: 'Field log.txt', selected: false })).toBeTruthy()
  for (const [, init] of request.mock.calls) {
    expect(new Headers(init.headers).get('X-CSRF-Token')).toBe('bound')
    expect(init.cache).toBe('no-store')
  }
})

it('renames once and refreshes two windows while preserving independent panes and tabs', async () => {
  const first = desktop()
  render(<SessionToken value="bound"><div data-testid="second"><Window /></div></SessionToken>)
  const second = within(screen.getByTestId('second'))
  await first.documents()
  fireEvent.click(await second.findByTitle('Documents'))
  first.click('New tab')
  first.click('Split view')
  const right = within(first.view.getByRole('group', { name: 'Second pane' }))
  fireEvent.doubleClick(right.getByRole('option', { name: 'Empty' }))
  const file = first.view.getByRole('option', { name: 'Field log.txt' })
  fireEvent.click(file)
  fireEvent.keyDown(file, { key: 'F2' })
  expect((screen.getByRole('textbox') as HTMLInputElement).selectionEnd).toBe(9)
  submit('New.txt')
  await second.findByRole('option', { name: 'New.txt' })
  await first.view.findByRole('option', { name: 'New.txt', selected: true })
  expect(right.getByText('This folder is empty.')).toBeTruthy()
  expect(first.writes).toEqual([{ path: '/api/v1/files/rename?folder=docs-id',
    body: { share: 'robin', revision: 'v1', name: 'Field log.txt', newName: 'New.txt' } }])
  fireEvent.click(first.view.getByRole('button', { name: 'Documents', pressed: false }))
  expect(first.view.getByRole('option', { name: 'New.txt', selected: false })).toBeTruthy()
})

it('validates names and cancels without writing, including from the context menu', async () => {
  const { documents, view, writes, click } = desktop()
  await documents()
  fireEvent.contextMenu(view.getByRole('option', { name: 'Field log.txt' }))
  fireEvent.click(screen.getByRole('menuitem', { name: /Rename/ }))
  submit('../invalid')
  expect(view.getByRole('alert').textContent).toMatch(/120/)
  fireEvent.keyDown(view.getByRole('textbox'), { key: 'Escape' })
  expect(view.queryByRole('dialog')).toBeNull()
  click('Up')
  click('Up')
  fireEvent.doubleClick(view.getByRole('option', { name: 'inbox' }))
  fireEvent.click(view.getByRole('option', { name: 'Read me.txt' }))
  expect((view.getByRole('button', { name: 'Rename' }) as HTMLButtonElement).disabled).toBe(true)
  expect(writes).toHaveLength(0)
})

it.each([[403, /permission/], [404, /no longer/], [409, /name is taken/], [503, /confirm/]] as const)(
  'explains a %i without showing a path or replaying writes', async (status, message) => {
    const { state, documents, view, click, writes } = desktop()
    await documents()
    fireEvent.click(view.getByRole('option', { name: state.file }))
    click('Rename')
    state.renameStatus = status
    state.file = ''
    submit('New.txt')
    expect((await view.findByRole('alert')).textContent).toMatch(message)
    await waitFor(() => expect(view.queryByRole('option', { name: 'Field log.txt' })).toBeNull())
    expect(document.body.textContent).not.toContain('/private/path')
    click('Up')
    expect(view.getByRole('option', { name: 'Documents' })).toBeTruthy()
    expect(writes).toHaveLength(1)
  },
)

it('distinguishes denial from empty folders and drops withdrawn shares and previews on refresh', async () => {
  const { state, documents, open, view, click } = desktop()
  await documents()
  await open(state.file)
  await view.findByText('Signed-in preview')
  state.folderStatus = 403
  click('Refresh')
  expect((await view.findByRole('alert')).textContent).toMatch(/permission/)
  expect(view.queryByText('Signed-in preview')).toBeNull()
  expect(view.queryByText('This folder is empty.')).toBeNull()
  state.shares = ['inbox']
  fireEvent.focus(window)
  await view.findByRole('option', { name: 'inbox' })
  expect(view.queryByText('Documents')).toBeNull()
  expect(view.queryByText('robin')).toBeNull()
})
