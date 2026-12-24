import { StrictMode } from 'react'
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Preview } from '../../Preview'
import { registry } from '../../desktop/registry'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('preserves the other note through edits, a cancelled close and a confirmed close', async () => {
  const confirm = vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true)
  vi.stubGlobal('confirm', confirm)
  render(<StrictMode><Preview apps={registry.apps} /></StrictMode>)
  const open = screen.getByRole('button', { name: 'Open Notes' })
  fireEvent.click(open)
  const first = await screen.findByRole('textbox')
  fireEvent.change(first, { target: { value: 'Lake' } })
  fireEvent.click(open)
  const other = within(screen.getByRole('region', { name: 'Notes 2' }))
  const second = await other.findByRole('textbox')
  expect((second as HTMLTextAreaElement).value).toBe('')
  fireEvent.change(second, { target: { value: 'Mountain' } })
  expect(screen.getByDisplayValue('Lake')).toBe(first)
  const firstMenu = screen.getByRole('combobox', { name: 'Actions for Notes 1' })
  act(() => firstMenu.focus())
  expect(document.activeElement).toBe(firstMenu)
  fireEvent.change(other.getByRole('combobox'), { target: { value: 'select-all' } })
  expect((second as HTMLTextAreaElement).selectionEnd).toBe(8)
  const close = screen.getByRole('button', { name: 'Close Notes 1' })
  fireEvent.click(close)
  expect(screen.getByDisplayValue('Lake')).toBe(first)
  fireEvent.click(close)
  expect(confirm).toHaveBeenCalledTimes(2)
  expect(screen.queryByDisplayValue('Lake')).toBeNull()
  expect(screen.getByDisplayValue('Mountain')).toBe(second)
  expect(other.getByText('Characters · 8')).toBeTruthy()
})
