import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { Preview } from '../Preview'
import { registry } from './registry'

afterEach(cleanup)

function show() {
  render(<Preview apps={registry.apps} />)
  return within(screen.getByRole('navigation', { name: 'Taskbar' }))
}

it('opens and dismisses app search without losing the invoker or searching typed notes', async () => {
  const bar = show()
  const toggle = bar.getByRole('button', { name: 'Search apps' })
  fireEvent.click(toggle)
  const input = screen.getByRole('combobox', { name: 'Search apps' })
  expect(document.activeElement).toBe(input)
  fireEvent.change(input, { target: { value: 'absent-app' } })
  expect(screen.getByRole('status').textContent).toBe('No matching apps')
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(screen.queryAllByRole('region')).toHaveLength(0)
  fireEvent.keyDown(input, { key: 'Escape' })
  expect(document.activeElement).toBe(toggle)
  fireEvent.keyDown(toggle, { key: '/' })
  fireEvent.click(screen.getByRole('option', { name: 'Notes' }))
  const editor = await screen.findByRole('textbox')
  editor.focus()
  fireEvent.keyDown(editor, { key: '/' })
  expect(screen.queryByRole('listbox')).toBeNull()
  fireEvent.click(toggle)
  fireEvent.pointerDown(editor)
  expect(screen.queryByRole('listbox')).toBeNull()
})

it('uses the registry, localized labels, English aliases and the selected keyboard result', async () => {
  const bar = show()
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  fireEvent.click(bar.getByLabelText('Apps suchen'))
  const input = screen.getByRole('combobox', { name: 'Apps suchen' })
  const list = screen.getByRole('listbox')
  expect(within(list).getByRole('option', { selected: true })).toBe(list.children[0])
  fireEvent.keyDown(input, { key: 'ArrowDown' })
  expect(input.getAttribute('aria-activedescendant')).toBe(list.children[1].id)
  fireEvent.change(input, { target: { value: '  NOTEs ' } })
  expect(screen.getByRole('option', { name: 'Notizen' })).toBeTruthy()
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(await screen.findByLabelText('Notiztext')).toBe(document.activeElement)
  expect(bar.getByLabelText('Zu Notizen 1 wechseln').getAttribute('aria-current')).toBe('true')
})

it('targets individual instances, restores focus and updates the taskbar when windows close', async () => {
  const bar = show()
  fireEvent.click(bar.getByLabelText('Notes'))
  const one = await screen.findByRole('textbox')
  fireEvent.click(screen.getByLabelText('Open Notes'))
  const two = screen.getAllByRole('textbox')[1]
  expect(document.activeElement).toBe(two)
  const first = bar.getByLabelText('Switch to Notes 1')
  first.focus()
  fireEvent.click(first)
  expect(document.activeElement).toBe(one)
  expect(first.getAttribute('aria-current')).toBe('true')
  expect(bar.getByLabelText('Switch to Notes 2').getAttribute('aria-current')).toBe('false')
  fireEvent.click(screen.getByLabelText('Close Notes 1'))
  expect(document.activeElement).toBe(two)
  expect(bar.queryByLabelText('Switch to Notes 1')).toBeNull()
  fireEvent.click(screen.getByLabelText('Close Notes 2'))
  expect(document.activeElement).toBe(screen.getByLabelText('Open Notes'))
  expect(bar.getByLabelText('Notes').hasAttribute('aria-current')).toBe(false)
})

it('minimizes without unmounting and restores the active editor, text and maximized state', async () => {
  const bar = show()
  fireEvent.click(screen.getByLabelText('Open Notes'))
  const editor = await screen.findByRole('textbox')
  fireEvent.change(editor, { target: { value: 'Harbor' } })
  fireEvent.click(screen.getByLabelText('Maximize Notes 1'))
  fireEvent.click(screen.getByLabelText('Minimize Notes 1'))
  expect(screen.queryByRole('textbox')).toBeNull()
  expect(bar.getByLabelText('Switch to Notes 1').getAttribute('aria-current')).toBe('false')
  fireEvent.click(bar.getByLabelText('Switch to Notes 1'))
  expect(screen.getByDisplayValue('Harbor')).toBe(editor)
  expect(document.activeElement).toBe(editor)
  fireEvent.click(screen.getByLabelText('Restore Notes 1'))
  expect(screen.getByLabelText('Maximize Notes 1')).toBeTruthy()
})
