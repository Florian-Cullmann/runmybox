import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Preview } from '../../Preview'
import { capture, restore, type DesktopLayout } from '../layout'
import { SessionLock } from '../SessionToken'
import { registry } from '../registry'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  sessionStorage.clear()
})

function viewport(width: number, height: number) {
  vi.stubGlobal('innerWidth', width)
  vi.stubGlobal('innerHeight', height)
  fireEvent.resize(window)
}

const apps = registry.apps.filter(app => !app.requiresSession)
const tap = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
const touch = () => vi.spyOn(navigator, 'maxTouchPoints', 'get').mockReturnValue(5)

it('keeps desktop controls and single-click selection on a narrow fine-pointer screen', async () => {
  viewport(390, 844)
  render(<Preview apps={apps} />)
  tap('Open File Manager')
  fireEvent.click(await screen.findByRole('option', { name: 'Photos' }))
  expect(screen.getByRole('option', { name: 'Photos', selected: true })).toBeTruthy()
  expect(screen.getByLabelText('Maximize File Manager 1')).toBeTruthy()
  expect(screen.getByLabelText('Taskbar')).toBeTruthy()
})

it('switches between live instances, rotates and respects close cancellation and the available apps', async () => {
  touch()
  viewport(390, 844)
  render(<Preview apps={apps} />)
  expect(screen.queryByLabelText('Open Settings')).toBeNull()
  expect(screen.queryByLabelText('Taskbar')).toBeNull()
  tap('Open Notes')
  const note = await screen.findByRole('textbox')
  fireEvent.change(note, { target: { value: 'sample draft' } })
  tap('Apps')
  viewport(844, 390)
  tap('Open Notes')
  expect((screen.getByRole('textbox') as HTMLTextAreaElement).value).toBe('')
  expect(screen.getAllByRole('region')).toHaveLength(1)
  tap('Apps')
  tap('Switch to Notes 1')
  viewport(390, 844)
  expect(screen.getByDisplayValue('sample draft')).toBe(note)
  vi.stubGlobal('confirm', vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true))
  tap('Close Notes 1')
  expect(screen.getByRole('textbox')).toBe(note)
  tap('Close Notes 1')
  tap('Close Notes 2')
  expect(screen.getByLabelText('Open Notes')).toBeTruthy()
})

it('projects saved windows full screen without changing their normal bounds or modes', async () => {
  touch()
  viewport(1440, 900)
  const normal = { left: 740, top: 320, width: 520, height: 310 }
  const saved: DesktopLayout = { version: 1, revision: 1, windows: [
    { appId: 'stopwatch', number: 2, normal, mode: 'right', layer: 0 },
    { appId: 'notes', number: 1, normal, mode: 'normal', layer: 1 },
  ] }
  const save = vi.fn(capture)
  const preferences = { clock: { left: 200, top: 90 }, pins: ['notes'] }
  const layout = { workspace: restore(saved, apps).workspace, canMonitor: false, preferences, save, flush: () => undefined }
  render(<Preview apps={apps} layout={layout} />)
  const note = await screen.findByLabelText('Note text')
  const frame = screen.getByRole('region', { name: 'Notes 1' })
  expect(frame.style.left).toBe('740px')
  expect(screen.getByLabelText('Clock and date')).toBeTruthy()
  viewport(393, 852)
  expect(screen.queryByLabelText('Clock and date')).toBeNull()
  expect(frame.style.left).toBe('')
  expect(frame.querySelector('[data-resize]')).toBeNull()
  expect(screen.queryByLabelText('Maximize Notes 1')).toBeNull()
  fireEvent.doubleClick(within(frame).getByRole('heading'))
  viewport(852, 393)
  tap('Apps')
  expect(save).toHaveBeenCalledTimes(1)
  tap('Switch to Stopwatch 2')
  await screen.findByRole('timer')
  expect(save.mock.results.at(-1)?.value).toEqual([{ ...saved.windows[0], layer: 2 }, saved.windows[1]])
  viewport(1440, 900)
  expect(screen.getByLabelText('Clock and date').style.left).toBe('200px')
  expect(save).toHaveBeenLastCalledWith(expect.anything(), preferences)
  expect(screen.getByLabelText('Note text')).toBe(note)
  expect(frame.style.left).toBe('740px')
  expect(frame.style.width).toBe('520px')
  expect(screen.getByRole('region', { name: 'Stopwatch 2' }).style.left).toBe('720px')
  expect(screen.getByLabelText('Restore Stopwatch 2')).toBeTruthy()
})

it('opens folders and image previews with a tap, returns to the list and keeps denied folders private', async () => {
  touch()
  viewport(375, 700)
  render(<Preview apps={apps} />)
  tap('Open File Manager')
  fireEvent.click(await screen.findByRole('option', { name: 'Photos' }))
  fireEvent.click(screen.getByRole('option', { name: 'Lake.webp' }))
  viewport(812, 375)
  expect(screen.getByRole('img', { name: 'Lake.webp' })).toBeTruthy()
  expect(screen.queryByRole('listbox')).toBeNull()
  expect(screen.queryByLabelText('Rename')).toBeNull()
  tap('Back')
  expect(screen.getByRole('option', { name: 'Lake.webp', selected: true })).toBeTruthy()
  tap('Up')
  tap('Folders')
  tap('Restricted')
  expect(screen.getByRole('alert').textContent).toContain('permissions')
  expect(screen.queryByRole('listbox')).toBeNull()
  tap('Back')
  expect(screen.getByRole('listbox', { name: 'Home' })).toBeTruthy()
})

it('counts new notices after a phone window replaces the desktop notification center', async () => {
  touch()
  viewport(1280, 720)
  render(<Preview apps={apps} />)
  tap('Open Notes')
  await screen.findByRole('textbox')
  tap('Notifications')
  viewport(390, 844)
  fireEvent.drop(screen.getByRole('main'))
  tap('Apps')
  expect(screen.getByLabelText('Notifications, 1 unread')).toBeTruthy()
})

it('offers the same session lock and private notifications from the phone switcher', async () => {
  touch()
  viewport(390, 844)
  const lock = vi.fn()
  const account = { user: 'robin', signOut: vi.fn() }
  render(<SessionLock value={lock}><Preview apps={apps} account={account} /></SessionLock>)
  tap('Open Notes')
  const note = await screen.findByRole('textbox')
  fireEvent.drop(screen.getByRole('main'))
  tap('Apps')
  expect(note.closest('section')?.inert).toBe(true)
  tap('Notifications, 1 unread')
  tap('Dismiss notification about File upload')
  tap('Close notifications')
  vi.stubGlobal('confirm', vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true))
  tap('Lock desktop')
  expect(lock).not.toHaveBeenCalled()
  tap('Lock desktop')
  expect(lock).toHaveBeenCalledOnce()
  expect(account.signOut).not.toHaveBeenCalled()
})

it('keeps language selection and confirmed sign-out accessible from Apps', () => {
  touch()
  viewport(844, 390)
  const account = { user: 'robin', signOut: vi.fn() }
  render(<Preview apps={registry.apps} account={account} />)
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  expect(screen.getByLabelText('Einstellungen öffnen')).toBeTruthy()
  vi.stubGlobal('confirm', vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true))
  tap('Abmelden')
  expect(account.signOut).not.toHaveBeenCalled()
  tap('Abmelden')
  expect(account.signOut).toHaveBeenCalledOnce()
})
