import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Preview } from '../../Preview'
import { registry } from '../registry'
import { CalendarFace } from './ClockWidget'
import { clockBounds } from './placement'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function add() {
  render(<Preview apps={registry.apps} />)
  const desktop = screen.getByRole('group', { name: 'Desktop' })
  fireEvent.contextMenu(desktop, { clientX: 320, clientY: 215 })
  fireEvent.click(screen.getByRole('menuitem', { name: 'Add clock widget' }))
  return within(screen.getByRole('complementary', { name: 'Clock and date' }))
}

it('keeps the initial workspace clear and allows keyboard placement and removal', () => {
  const view = add()
  const clock = screen.getByRole('complementary', { name: 'Clock and date' })
  const before = parseFloat(clock.style.left)
  fireEvent.keyDown(view.getByRole('button', { name: /Move clock/ }), { key: 'ArrowLeft' })
  expect(parseFloat(clock.style.left)).toBe(before - 16)
  fireEvent.click(screen.getByLabelText('Open Stopwatch'))
  expect(screen.getByLabelText('Minimize Stopwatch 1')).toBeTruthy()
  const remove = view.getByRole('button', { name: 'Remove clock widget' })
  remove.focus()
  fireEvent.click(remove)
  expect(screen.queryByRole('complementary')).toBeNull()
  expect(document.activeElement).toBe(screen.getByRole('group', { name: 'Desktop' }))
  fireEvent.keyDown(document.activeElement!, { key: 'F10', shiftKey: true })
  expect(screen.getByRole('menuitem', { name: 'Add clock widget' })).toBeTruthy()
})

it('commits completed drags but cancels an interrupted drag', () => {
  const move = add().getByRole('button', { name: /Move clock/ })
  const clock = screen.getByRole('complementary')
  move.setPointerCapture = vi.fn()
  const point = { pointerId: 7, button: 0, clientX: 760, clientY: 40 }
  fireEvent.pointerDown(move, point)
  fireEvent.pointerMove(move, { ...point, clientY: 150 })
  expect(clock.style.top).toBe('134px')
  fireEvent.pointerCancel(move, point)
  expect(clock.style.top).toBe('24px')
  fireEvent.pointerDown(move, point)
  fireEvent.pointerUp(move, { ...point, clientY: 150 })
  expect(clock.style.top).toBe('134px')
})

it('fits a compact workspace without losing the large-screen coordinates', () => {
  const saved = { left: 1030, top: 410 }
  const compact = clockBounds({ width: 385, height: 325 }, saved)
  expect(compact.left + compact.width).toBeLessThan(385)
  expect(compact.top + compact.height).toBeLessThan(325)
  expect(clockBounds({ width: 1440, height: 860 }, saved)).toMatchObject(saved)
})

it('renders a local week across month boundaries and handles a missing clock', () => {
  const view = render(<CalendarFace now={new Date(2026, 11, 31, 23, 58)} />)
  expect(screen.getByText('23:58')).toBeTruthy()
  expect(screen.getByText('1')).toBeTruthy()
  view.rerender(<CalendarFace now={new Date(NaN)} />)
  expect(screen.getByRole('status').textContent).toBe('Local time unavailable')
})
