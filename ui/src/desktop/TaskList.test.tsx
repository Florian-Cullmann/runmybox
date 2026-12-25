import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Preview } from '../Preview'
import { AuthenticatedDesktop } from '../session/ServerDesktop'
import { registry } from './registry'

afterEach(() => {
  cleanup()
  sessionStorage.clear()
  vi.unstubAllGlobals()
})

function task(name: string) {
  return within(screen.getByRole('navigation')).getByRole('button', { name })
}

function edit(name: string) {
  return within(screen.getByRole('dialog')).getByRole('button', { name })
}

function tasks() {
  const bar = screen.getByRole('navigation')
  return Array.from(bar.querySelectorAll('button[data-pinned]'), button => button.getAttribute('aria-label'))
}

it('keeps focus on the selected app when reordering and falls back to the pin control after removal', () => {
  const apps = registry.apps.filter(app => ['browser', 'notes', 'stopwatch'].includes(app.appId))
  render(<Preview apps={apps} />)
  const notes = task('Notes')
  fireEvent.keyDown(notes, { key: 'F10', shiftKey: true })
  expect(document.activeElement).toBe(edit('Unpin Notes'))
  fireEvent.keyDown(edit('Unpin Notes'), { key: 'ArrowDown' })
  expect(document.activeElement).toBe(edit('Unpin Stopwatch'))
  fireEvent.keyDown(edit('Unpin Stopwatch'), { key: 'ArrowUp' })
  expect(document.activeElement).toBe(edit('Unpin Notes'))
  fireEvent.keyDown(edit('Unpin Notes'), { key: 'ArrowLeft' })
  expect(tasks()).toEqual(['Notes', 'Browser', 'Stopwatch'])
  expect(edit('Move Notes left').hasAttribute('disabled')).toBe(true)
  expect(document.activeElement).toBe(edit('Unpin Notes'))
  fireEvent.click(edit('Move Notes right'))
  expect(document.activeElement).toBe(edit('Move Notes right'))
  fireEvent.keyDown(document.activeElement!, { key: 'Escape' })
  expect(document.activeElement).toBe(notes)
  fireEvent.contextMenu(notes)
  fireEvent.click(edit('Unpin Notes'))
  expect(tasks()).toEqual(['Browser', 'Stopwatch'])
  fireEvent.keyDown(edit('Pin Notes'), { key: 'Escape' })
  expect(document.activeElement).toBe(task('Taskbar apps'))
})

it('preserves independent running and minimized instances, their edits and the active indicator', async () => {
  render(<Preview apps={registry.apps} />)
  fireEvent.click(task('Notes'))
  const first = await screen.findByRole('textbox')
  fireEvent.change(first, { target: { value: 'Harbor' } })
  fireEvent.click(screen.getByLabelText('Minimize Notes 1'))
  fireEvent.click(screen.getByLabelText('Open Notes'))
  const second = screen.getByRole('textbox')
  fireEvent.change(second, { target: { value: 'Forest' } })
  fireEvent.contextMenu(task('Switch to Notes 2'))
  fireEvent.click(edit('Unpin Notes'))
  fireEvent.pointerDown(task('Switch to Notes 1'))
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(tasks().slice(-2)).toEqual(['Switch to Notes 1', 'Switch to Notes 2'])
  expect(task('Switch to Notes 1').getAttribute('aria-description')).toBe('Not pinned')
  expect(task('Switch to Notes 2').getAttribute('aria-current')).toBe('true')
  fireEvent.click(task('Switch to Notes 1'))
  expect(screen.getByDisplayValue('Harbor')).toBe(first)
  expect(document.activeElement).toBe(first)
  expect(task('Switch to Notes 2').getAttribute('aria-current')).toBe('false')
  fireEvent.click(task('Switch to Notes 2'))
  expect(screen.getByDisplayValue('Forest')).toBe(second)
  expect(document.activeElement).toBe(second)
  fireEvent.click(screen.getByLabelText('Close Notes 2'))
  fireEvent.click(screen.getByLabelText('Close Notes 1'))
  expect(tasks()).not.toContain('Notes')
})

it('keeps search and pinning available with an empty taskbar and localizes the controls', async () => {
  render(<Preview apps={registry.apps.filter(app => app.appId === 'notes')} />)
  fireEvent.click(task('Taskbar apps'))
  fireEvent.click(edit('Unpin Notes'))
  expect(tasks()).toEqual([])
  fireEvent.keyDown(edit('Pin Notes'), { key: 'Escape' })
  fireEvent.keyDown(task('Taskbar apps'), { key: '/' })
  fireEvent.keyDown(screen.getByRole('combobox', { name: 'Search apps' }), { key: 'Enter' })
  await screen.findByRole('textbox')
  expect(tasks()).toEqual(['Switch to Notes 1'])
  fireEvent.click(screen.getByLabelText('Close Notes 1'))
  expect(tasks()).toEqual([])
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  fireEvent.click(task('Apps in der Taskleiste'))
  fireEvent.click(edit('Notizen anheften'))
  expect(tasks()).toEqual(['Notizen'])
  expect(task('Notizen').getAttribute('aria-description')).toBe('Angeheftet')
})

it('reloads account pins alongside wallpaper and skips unavailable apps without losing their slots', async () => {
  let preferences = { wallpaper: 'tide', pins: ['notes', 'absent', 'browser'] }
  const request = vi.fn(async (url: string, init: RequestInit) => {
    if (url === '/api/v1/session') return Response.json({ user: 'robin', csrf: 'sample', remainingMs: 1800000 })
    if (url !== '/api/v1/desktop/layout') return new Response(null, { status: 403 })
    if (init.method === 'PUT') preferences = JSON.parse(String(init.body)).preferences
    return Response.json({ version: 1, revision: 1, windows: [], preferences })
  })
  vi.stubGlobal('fetch', request)
  const view = render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByLabelText('Taskbar')
  expect(tasks()).toEqual(['Notes', 'Browser'])
  fireEvent.click(task('Taskbar apps'))
  expect(screen.getByRole('dialog').textContent).not.toContain('absent')
  fireEvent.click(edit('Move Browser left'))
  fireEvent.click(edit('Pin Stopwatch'))
  await waitFor(() => expect(preferences).toEqual({ wallpaper: 'tide', pins: ['browser', 'absent', 'notes', 'stopwatch'] }))
  view.unmount()
  render(<AuthenticatedDesktop apps={registry.apps} />)
  await screen.findByLabelText('Taskbar')
  expect(tasks()).toEqual(['Browser', 'Notes', 'Stopwatch'])
  expect(task('Sign out')).toBeTruthy()
})
