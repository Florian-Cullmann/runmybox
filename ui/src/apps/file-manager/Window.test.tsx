import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { Preview } from '../../Preview'
import { registry } from '../../desktop/registry'
import { sample } from './sample'
import { FileManager } from './Window'
import { location, navigate, newPane, select } from './workspace'

afterEach(cleanup)

const first = () => within(screen.getByRole('group', { name: 'First pane' }))
const row = (name: string) => first().getByRole('option', { name })
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))

it('remembers selections when going back, forward or branching into another folder', () => {
  const home = select(newPane('home'), ['photos'])
  const photos = select(navigate(home, 'photos'), ['lake'])
  const back = navigate(photos, -1)
  expect(location(back)).toBe('home')
  expect(back.selections.home).toEqual(['photos'])
  expect(navigate(back, 1)).toEqual(photos)
  const newPath = navigate(back, 'docs')
  expect(navigate(newPath, 1)).toBe(newPath)
})

it('isolates tab folders and both panes and retains the preview when switching tabs', () => {
  render(<FileManager catalog={sample} />)
  fireEvent.doubleClick(row('Photos'))
  fireEvent.click(row('Lake.webp'))
  click('Preview')
  expect(screen.getByRole('img', { name: 'Lake.webp' })).toBeTruthy()
  click('New tab')
  click('Up')
  fireEvent.doubleClick(row('Documents'))
  fireEvent.click(row('Notes.txt'))
  click('Split view')
  const other = within(screen.getByRole('group', { name: 'Second pane' }))
  fireEvent.click(other.getByRole('option', { name: 'Field log.txt' }))
  expect(row('Notes.txt').getAttribute('aria-selected')).toBe('true')
  expect(other.getByRole('option', { name: 'Field log.txt', selected: true })).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'Photos', pressed: false }))
  expect(row('Lake.webp').getAttribute('aria-selected')).toBe('true')
  expect(screen.getByRole('img', { name: 'Lake.webp' })).toBeTruthy()
})

it('distinguishes no matches, empty and inaccessible folders without leaking a count', () => {
  render(<FileManager catalog={sample} />)
  fireEvent.change(screen.getByLabelText('Search this folder'), { target: { value: 'absent' } })
  expect(first().getByText('No matching items.')).toBeTruthy()
  const tree = within(screen.getByRole('navigation', { name: 'Folders' }))
  fireEvent.click(tree.getByText('Empty'))
  expect(first().getByText('This folder is empty.')).toBeTruthy()
  fireEvent.click(tree.getByText('Restricted'))
  expect(first().getByRole('alert').textContent).toContain('permissions')
  expect(screen.queryByText(/Items ·/)).toBeNull()
  expect(first().queryByRole('listbox')).toBeNull()
})

it('keeps the selection and path in a second window independent', async () => {
  render(<Preview apps={registry.apps} />)
  click('Open File Manager')
  fireEvent.doubleClick(await screen.findByRole('option', { name: 'Photos' }))
  fireEvent.click(row('Lake.webp'))
  click('Open File Manager')
  const second = within(screen.getByRole('region', { name: 'File Manager 2' }))
  fireEvent.doubleClick(second.getByRole('option', { name: 'Documents' }))
  fireEvent.click(second.getByRole('option', { name: 'Notes.txt' }))
  click('Switch to File Manager 1')
  expect(screen.getByRole('option', { name: 'Lake.webp', selected: true })).toBeTruthy()
  expect(second.getByRole('option', { name: 'Notes.txt', selected: true })).toBeTruthy()
})

it('extends, toggles and selects the range and returns keyboard focus on Escape', () => {
  render(<FileManager catalog={sample} />)
  fireEvent.click(row('Documents'))
  fireEvent.click(row('Photos'), { shiftKey: true })
  expect(first().getAllByRole('option', { selected: true })).toHaveLength(3)
  fireEvent.click(row('Empty'), { metaKey: true })
  expect(first().getAllByRole('option', { selected: true })).toHaveLength(2)
  const target = row('Photos')
  fireEvent.contextMenu(target, { clientX: 120, clientY: 210 })
  const menu = screen.getByRole('menu')
  fireEvent.keyDown(menu, { key: 'ArrowDown' })
  expect(document.activeElement).toBe(within(menu).getByRole('menuitem', { name: 'Cut' }))
  fireEvent.keyDown(menu, { key: 'Escape' })
  expect(document.activeElement).toBe(target)
  expect(screen.queryByRole('menu')).toBeNull()
  fireEvent.keyDown(target, { key: 'a', ctrlKey: true })
  expect(first().getAllByRole('option', { selected: true })).toHaveLength(6)
})

it('copies a text selection into Notes via the action picker without a system clipboard', async () => {
  render(<Preview apps={registry.apps} />)
  click('Open File Manager')
  fireEvent.doubleClick(await screen.findByRole('option', { name: 'Documents' }))
  fireEvent.click(row('Notes.txt'))
  fireEvent.keyDown(row('Notes.txt'), { key: 'c', metaKey: true })
  click('Open Notes')
  const editor = await screen.findByRole('textbox')
  fireEvent.change(screen.getByLabelText('Actions for Notes 1'), { target: { value: 'paste-files' } })
  expect((editor as HTMLTextAreaElement).value).toBe('Meet at the pier at nine.\n')
  expect(row('Notes.txt').getAttribute('aria-selected')).toBe('true')
})

it('keeps external drops separate from the internal clipboard and rejects uploads', () => {
  render(<Preview apps={registry.apps} />)
  const desktop = screen.getByRole('main')
  expect(fireEvent.drop(desktop, { dataTransfer: { files: [new File(['test'], 'sample.txt')] } })).toBe(false)
  expect(screen.getByRole('alert').textContent).toContain('File uploads aren’t available yet.')
  click('Dismiss')
  expect(screen.queryByRole('alert')).toBeNull()
})
