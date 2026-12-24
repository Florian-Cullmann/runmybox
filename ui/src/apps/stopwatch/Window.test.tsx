import { StrictMode } from 'react'
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Preview } from '../../Preview'
import { registry } from '../../desktop/registry'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

it('releases only the closed stopwatch interval and preserves the other elapsed time', async () => {
  render(<StrictMode><Preview apps={registry.apps} /></StrictMode>)
  const open = screen.getByRole('button', { name: 'Open Stopwatch' })
  fireEvent.click(open)
  await screen.findByRole('timer')
  fireEvent.click(open)
  const first = within(screen.getByRole('region', { name: 'Stopwatch 1' }))
  const second = within(screen.getByRole('region', { name: 'Stopwatch 2' }))
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'performance'] })
  fireEvent.click(first.getByText('Start'))
  act(() => vi.advanceTimersByTime(1200))
  expect(first.getByRole('timer').textContent).toBe('00:01.2')
  expect(second.getByRole('timer').textContent).toBe('00:00.0')
  fireEvent.click(second.getByText('Start'))
  act(() => vi.advanceTimersByTime(500))
  expect(vi.getTimerCount()).toBe(2)
  fireEvent.click(first.getByRole('button', { name: 'Close Stopwatch 1' }))
  expect(vi.getTimerCount()).toBe(1)
  act(() => vi.advanceTimersByTime(600))
  expect(second.getByRole('timer').textContent).toBe('00:01.1')
  fireEvent.click(second.getByText('Pause'))
  expect(vi.getTimerCount()).toBe(0)
  act(() => vi.advanceTimersByTime(1000))
  fireEvent.click(second.getByText('Resume'))
  act(() => vi.advanceTimersByTime(200))
  expect(second.getByRole('timer').textContent).toBe('00:01.3')
  fireEvent.click(second.getByText('Reset'))
  expect(vi.getTimerCount()).toBe(0)
  expect(second.getByRole('timer').textContent).toBe('00:00.0')
  fireEvent.click(second.getByText('Start'))
  cleanup()
  expect(vi.getTimerCount()).toBe(0)
})
