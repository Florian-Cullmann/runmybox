import { StrictMode } from 'react'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Preview } from '../Preview'
import { AuthenticatedDesktop } from '../session/ServerDesktop'
import { registry } from './registry'

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  vi.unstubAllGlobals()
})

function click(name: string) {
  fireEvent.click(screen.getByRole('button', { name }))
}

function drop() {
  fireEvent.drop(screen.getByRole('main'), {
    dataTransfer: { files: [new File(['secret contents'], 'private-name.txt')] },
  })
}

it('reviews a real drop offline without moving the active window or exposing file data', async () => {
  const request = vi.fn().mockRejectedValue(new Error('offline'))
  vi.stubGlobal('fetch', request)
  render(<Preview apps={registry.apps} />)
  click('Open Notes')
  const editor = await screen.findByRole('textbox')
  fireEvent.change(editor, { target: { value: 'sample draft' } })
  drop()
  expect(document.activeElement).toBe(editor)
  expect(screen.getByRole('alert').textContent).toContain('upload files')
  click('Dismiss')
  const toggle = screen.getByLabelText('Notifications, 1 unread')
  fireEvent.click(toggle)
  const panel = screen.getByRole('dialog', { name: 'Notifications' })
  expect(panel.id).toBe(toggle.getAttribute('aria-controls'))
  expect(panel.textContent).toContain('an open folder in the signed-in File Manager')
  expect(panel.outerHTML).not.toMatch(/private-name|secret contents|sample draft/)
  expect(document.activeElement).toBe(screen.getByLabelText('Close notifications'))
  expect(screen.getByLabelText('Switch to Notes 1').getAttribute('aria-current')).toBe('true')
  fireEvent.keyDown(document.activeElement!, { key: 'Escape' })
  expect(document.activeElement).toBe(toggle)
  expect(toggle.getAttribute('aria-expanded')).toBe('false')
  expect(screen.queryByRole('dialog')).toBeNull()
  click('Notifications')
  click('Dismiss notification about File upload')
  expect(screen.getByRole('status').textContent).toBe('No notifications')
  expect(document.activeElement).toBe(screen.getByLabelText('Close notifications'))
  click('Close notifications')
  expect(document.activeElement).toBe(toggle)
  expect(screen.getByDisplayValue('sample draft')).toBe(editor)
  expect(request).not.toHaveBeenCalled()
  expect(sessionStorage.length).toBe(0)
})

it('keeps the newest occurrence per kind, translates on review and moves focus after dismissal', () => {
  render(<StrictMode><Preview apps={[]} layoutIssue="layoutChanged" /></StrictMode>)
  drop()
  drop()
  click('Notifications, 2 unread')
  expect(screen.queryByRole('alert')).toBeNull()
  const items = screen.getAllByRole('listitem')
  expect(items).toHaveLength(2)
  expect(items[0].textContent).toContain('File upload')
  expect(items[1].textContent).toContain('Unsaved edits will be lost')
  fireEvent.pointerDown(screen.getByLabelText('Language'))
  expect(screen.queryByRole('dialog')).toBeNull()
  drop()
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  click('Benachrichtigungen, 1 ungelesen')
  const panel = within(screen.getByRole('dialog', { name: 'Benachrichtigungen' }))
  expect(panel.getByText(/geöffneten Ordner/)).toBeTruthy()
  click('Benachrichtigung „Datei-Upload“ entfernen')
  expect(document.activeElement).toBe(panel.getByLabelText('Benachrichtigung „Fensterlayout“ entfernen'))
  expect(panel.getByText(/Ungespeicherte Änderungen gehen verloren/)).toBeTruthy()
  act(() => screen.getByLabelText('Apps suchen').focus())
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('updates an open center without a second alert or stealing focus', () => {
  const view = render(<Preview apps={[]} />)
  click('Notifications')
  expect(screen.getByRole('status').textContent).toBe('No notifications')
  view.rerender(<Preview apps={[]} layoutIssue="layoutFailed" />)
  expect(screen.getByText(/Layout not saved/)).toBeTruthy()
  expect(screen.queryByRole('alert')).toBeNull()
  expect(document.activeElement).toBe(screen.getByLabelText('Close notifications'))
  click('Dismiss notification about Desktop layout')
  view.rerender(<Preview apps={[]} layoutIssue="layoutFailed" />)
  expect(screen.getByRole('status').textContent).toBe('No notifications')
  click('Close notifications')
  expect(screen.getByLabelText('Notifications')).toBeTruthy()
})

it('keeps keyboard focus on the taskbar when app search replaces the panel', () => {
  render(<Preview apps={registry.apps} />)
  click('Notifications')
  fireEvent.keyDown(screen.getByLabelText('Close notifications'), { key: '/' })
  expect(screen.queryByRole('dialog')).toBeNull()
  fireEvent.keyDown(screen.getByRole('combobox', { name: 'Search apps' }), { key: 'Escape' })
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Search apps' }))
})

it.each(['sign-out', 'access revocation'])('clears open messages on %s and starts the next account empty', async reason => {
  const session = (user: string) => Response.json({ user, csrf: 'sample', remainingMs: 1800000 })
  const layout = () => Response.json({ version: 1, revision: 0, windows: [] })
  const request = vi.fn<typeof fetch>()
    .mockResolvedValueOnce(session('robin')).mockResolvedValueOnce(layout())
    .mockResolvedValueOnce(new Response(null, { status: reason === 'sign-out' ? 204 : 403 }))
    .mockResolvedValueOnce(session('morgan')).mockResolvedValueOnce(layout())
  vi.stubGlobal('fetch', request)
  vi.stubGlobal('confirm', () => true)
  const replace = vi.fn()
  vi.stubGlobal('location', { replace })
  const first = render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByText('robin')
  drop()
  click('Notifications, 1 unread')
  expect(screen.getByText('File upload')).toBeTruthy()
  expect(request).toHaveBeenCalledTimes(2)
  if (reason === 'sign-out') {
    click('Sign out')
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/login'))
  } else {
    fireEvent.focus(window)
    expect((await screen.findByRole('alert')).textContent).toContain('cannot open')
  }
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(screen.queryByText('File upload')).toBeNull()
  expect(Object.keys(sessionStorage)).toEqual(['language'])
  first.unmount()
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByText('morgan')
  click('Notifications')
  expect(screen.getByRole('status').textContent).toBe('No notifications')
})
