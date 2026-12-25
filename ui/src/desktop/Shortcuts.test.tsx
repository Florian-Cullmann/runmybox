import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Preview } from '../Preview'
import type { Bounds } from './bounds'
import { registry } from './registry'
import { moveShortcut, shortcutLayout } from './shortcutLayout'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const ids = ['browser', 'file-manager', 'notes', 'settings', 'stopwatch']
const wide = { width: 1280, height: 674 }

function separate(first: Bounds, second: Bounds) {
  expect(first.left + first.width <= second.left || second.left + second.width <= first.left ||
    first.top + first.height <= second.top || second.top + second.height <= first.top).toBe(true)
}

it('fits colliding edge positions around a reserved rectangle without changing the saved layout', () => {
  const saved = ids.map((appId, i) => ({ appId, left: 1100, top: 100 + i * 110 }))
  const before = shortcutLayout(ids, wide, saved)
  const small = { width: 375, height: 354 }
  const widget = { left: 145, top: 8, width: 220, height: 145 }
  const boxes = shortcutLayout(ids, small, saved, widget)
  const all = [...boxes.values()]
  expect(all).toHaveLength(ids.length)
  all.forEach((box, i) => {
    expect(box.left).toBeGreaterThanOrEqual(0)
    expect(box.top).toBeGreaterThanOrEqual(0)
    expect(box.left + box.width).toBeLessThanOrEqual(small.width)
    expect(box.top + box.height).toBeLessThanOrEqual(small.height)
    separate(box, widget)
    for (const other of all.slice(i + 1)) separate(box, other)
  })
  const dropped = moveShortcut(boxes, 'notes', small, widget, false, widget)
  separate(dropped, widget)
  expect(shortcutLayout(ids, wide, saved)).toEqual(before)
  expect(before.get('stopwatch')).toMatchObject({ left: 1100, top: 540 })
})

it('allows free placement, avoids occupied destinations, and skips neighbors with the arrow keys', () => {
  const boxes = shortcutLayout(ids, wide)
  const desired = { left: 337, top: 291 }
  const placed = moveShortcut(boxes, 'notes', wide, desired, false)
  expect(placed).toMatchObject(desired)
  boxes.set('notes', placed)
  const next = moveShortcut(boxes, 'browser', wide, desired, false)
  separate(next, placed)
  expect(Math.abs(next.top - placed.top)).toBeLessThan(100)
  const start = boxes.get('settings')!
  const down = moveShortcut(boxes, 'settings', wide, { ...start, top: start.top + 16 }, true)
  expect(down.left).toBe(start.left)
  expect(down.top).toBeGreaterThan(boxes.get('stopwatch')!.top)
})

it('keeps a scrollable fallback when the viewport cannot hold every shortcut', () => {
  const boxes = shortcutLayout(ids, { width: 102, height: 100 })
  const all = [...boxes.values()]
  expect(all).toHaveLength(ids.length)
  all.slice(1).forEach((box, i) => {
    expect(box.top).toBeGreaterThanOrEqual(all[i].top + all[i].height)
  })
})

function drag(target: HTMLElement, x: number, y: number) {
  const start = { pointerId: 7, button: 0, isPrimary: true, clientX: 30, clientY: 40 }
  fireEvent.pointerDown(target, start)
  const end = { ...start, clientX: start.clientX + x, clientY: start.clientY + y }
  fireEvent.pointerMove(target, end)
  return end
}

it('fits shortcuts around the clock without overwriting their saved position', () => {
  render(<Preview apps={registry.apps} />)
  const icon = screen.getByLabelText('Open Browser')
  const box = (el: HTMLElement) => ({
    left: parseInt(el.style.left), top: parseInt(el.style.top),
    width: parseInt(el.style.width), height: parseInt(el.style.height),
  })
  fireEvent.pointerUp(icon, drag(icon, window.innerWidth - 268 - box(icon).left, 24 - box(icon).top))
  const preferred = box(icon)
  const desktop = screen.getByRole('group', { name: 'Desktop' })
  fireEvent.contextMenu(desktop)
  fireEvent.click(screen.getByRole('menuitem', { name: 'Add clock widget' }))
  const clock = screen.getByRole('complementary', { name: 'Clock and date' })
  expect(box(clock).left).toBe(preferred.left)
  separate(box(clock), box(icon))
  fireEvent.click(screen.getByLabelText('Remove clock widget'))
  expect(box(icon)).toEqual(preferred)
})

it('cancels interrupted drags and suppresses only the click produced by a drag', async () => {
  render(<Preview apps={registry.apps} />)
  const button = screen.getByLabelText('Open Notes')
  const start = parseInt(button.style.left)
  const still = drag(button, 1, 0)
  fireEvent.keyDown(window, { key: 'Escape' })
  fireEvent.pointerUp(button, still)
  fireEvent.click(button, { detail: 1 })
  expect(screen.queryByRole('region')).toBeNull()
  const first = drag(button, 198, 102)
  expect(parseInt(button.style.left)).toBe(start + 198)
  fireEvent.keyDown(window, { key: 'Escape' })
  fireEvent.pointerUp(button, first)
  expect(parseInt(button.style.left)).toBe(start)
  fireEvent.pointerCancel(button, drag(button, 299, 4))
  expect(parseInt(button.style.left)).toBe(start)
  fireEvent.pointerUp(button, drag(button, 301, 1))
  fireEvent.click(button, { detail: 1 })
  expect(screen.queryByRole('region')).toBeNull()
  expect(parseInt(button.style.left)).toBe(start + 301)
  fireEvent.pointerUp(button, drag(button, 2, 1))
  fireEvent.click(button, { detail: 1 })
  expect(await screen.findByRole('textbox')).toBeTruthy()
  fireEvent.click(screen.getByLabelText('Close Notes 1'))
  expect(document.activeElement).toBe(button)
})

it('moves from the keyboard menu, cancels, resets and opens from the same shortcut', async () => {
  render(<Preview apps={registry.apps} />)
  const button = screen.getByLabelText('Open Notes')
  const start = parseInt(button.style.left)
  fireEvent.keyDown(button, { key: 'F10', shiftKey: true })
  fireEvent.click(screen.getByRole('menuitem', { name: 'Move shortcut' }))
  expect(document.activeElement).toBe(button)
  expect(screen.getByRole('status').textContent).toContain('Arrow keys')
  fireEvent.keyDown(button, { key: 'ArrowRight' })
  fireEvent.keyDown(button, { key: 'Escape' })
  expect(parseInt(button.style.left)).toBe(start)
  fireEvent.keyDown(button, { key: 'm' })
  fireEvent.keyDown(button, { key: 'ArrowRight' })
  fireEvent.keyDown(button, { key: 'ArrowDown', shiftKey: true })
  fireEvent.keyDown(button, { key: 'Enter' })
  expect(parseInt(button.style.left)).toBe(start + 16)
  expect(screen.queryByRole('region')).toBeNull()
  fireEvent.contextMenu(button)
  fireEvent.click(screen.getByRole('menuitem', { name: 'Reset all shortcuts' }))
  expect(document.activeElement).toBe(button)
  expect(parseInt(button.style.left)).toBe(start)
  fireEvent.keyDown(button, { key: 'ContextMenu' })
  fireEvent.click(screen.getByRole('menuitem', { name: 'Open Notes' }))
  expect(await screen.findByRole('textbox')).toBeTruthy()
})

it('receives a sample file on the moved icon without moving its source', async () => {
  render(<Preview apps={registry.apps} />)
  const button = screen.getByLabelText('Open Notes')
  fireEvent.pointerUp(button, drag(button, 260, 100))
  const left = button.style.left
  fireEvent.click(screen.getByLabelText('Open File Manager'))
  fireEvent.doubleClick(await screen.findByRole('option', { name: 'Documents' }))
  const file = screen.getByRole('option', { name: 'Notes.txt' })
  vi.spyOn(document, 'elementFromPoint').mockReturnValue(button.querySelector('img'))
  const end = drag(file, 300, 160)
  expect(button.hasAttribute('data-drop-target')).toBe(true)
  fireEvent.pointerUp(file, end)
  expect((await screen.findByRole<HTMLTextAreaElement>('textbox', { name: 'Note text' })).value)
    .toBe('Meet at the pier at nine.\n')
  expect(button.hasAttribute('data-drop-target')).toBe(false)
  expect(button.style.left).toBe(left)
  expect(screen.getByRole('option', { name: 'Notes.txt' })).toBe(file)
})
