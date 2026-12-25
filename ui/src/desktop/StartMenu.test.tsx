import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { Preview } from '../Preview'
import { appName, registry } from './registry'

afterEach(cleanup)

const apps = registry.apps.filter(app => !app.requiresSession)

function show(language = 'en') {
  render(<Preview apps={apps} initialLanguage={language} />)
  const start = screen.getByRole('button', { name: language === 'de' ? 'Startmenü' : 'Start menu' })
  fireEvent.click(start)
  const menu = within(screen.getByRole('dialog'))
  const input = menu.getByRole('searchbox')
  expect(document.activeElement).toBe(input)
  return { start, menu, input }
}

it('browses only available apps in two columns and restores focus on Escape', () => {
  const { start, menu, input } = show()
  expect(start.getAttribute('aria-expanded')).toBe('true')
  expect(start.getAttribute('aria-controls')).toBe(screen.getByRole('dialog').id)
  const buttons = menu.getAllByRole('button')
  expect(buttons.map(button => button.textContent)).toEqual(apps.map(app => appName(app, 'en')))
  function move(key: string, target: HTMLElement) {
    fireEvent.keyDown(document.activeElement!, { key })
    expect(document.activeElement).toBe(target)
  }
  move('ArrowDown', buttons[0])
  move('ArrowRight', buttons[1])
  move('ArrowDown', buttons[3])
  move('ArrowUp', buttons[1])
  move('Home', buttons[0])
  move('End', buttons.at(-1)!)
  move('ArrowLeft', buttons.at(-2)!)
  move('Home', buttons[0])
  move('ArrowUp', input)
  move('ArrowUp', buttons.at(-1)!)
  move('ArrowDown', input)
  move('ArrowDown', buttons[0])
  move('Escape', start)
  expect(start.getAttribute('aria-expanded')).toBe('false')
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('matches localized and English names, launches into the editor and remembers the Start button', async () => {
  const { start, menu, input } = show('de')
  for (const value of [' Notes ', 'NOTIZ']) {
    fireEvent.change(input, { target: { value } })
    expect(menu.getByRole('button', { name: 'Notizen' })).toBeTruthy()
    expect(menu.queryByRole('button', { name: 'Stoppuhr' })).toBeNull()
  }
  fireEvent.keyDown(input, { key: 'Enter', isComposing: true })
  expect(document.activeElement).toBe(input)
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(await screen.findByLabelText('Notiztext')).toBe(document.activeElement)
  expect(screen.queryByRole('dialog')).toBeNull()
  fireEvent.click(screen.getByLabelText('Notizen 1 schließen'))
  expect(document.activeElement).toBe(start)
})

it('keeps a way back after a miss and ignores Enter until there is a match', () => {
  const { start, menu, input } = show()
  fireEvent.change(input, { target: { value: 'absent-app' } })
  fireEvent.keyDown(input, { key: 'ArrowDown' })
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(menu.getByRole('status').textContent).toBe('No matching apps')
  expect(screen.queryByRole('region')).toBeNull()
  fireEvent.click(menu.getByRole('button', { name: 'All apps' }))
  expect(document.activeElement).toBe(input)
  expect(menu.getAllByRole('button')).toHaveLength(apps.length)
  fireEvent.keyDown(input, { key: 'Escape' })
  expect(document.activeElement).toBe(start)
})

it('launches each chosen instance separately', async () => {
  const { start, menu } = show()
  fireEvent.click(menu.getByRole('button', { name: 'Notes' }))
  const editor = await screen.findByRole('textbox')
  fireEvent.change(editor, { target: { value: 'Existing note' } })
  fireEvent.click(start)
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Notes' }))
  expect(screen.getByDisplayValue('Existing note')).toBe(editor)
  expect(screen.getAllByRole('textbox')[1]).toBe(document.activeElement)
})

it('dismisses outside Start, resets the query and leaves the global search shortcut available', () => {
  const { start, input } = show()
  const search = screen.getByRole('button', { name: 'Search apps' })
  fireEvent.change(input, { target: { value: 'abc' } })
  fireEvent.keyDown(input, { key: '/' })
  expect(screen.queryByRole('listbox')).toBeNull()
  fireEvent.pointerDown(screen.getByRole('main'))
  expect(screen.queryByRole('dialog')).toBeNull()
  fireEvent.click(start)
  expect((screen.getByRole('searchbox') as HTMLInputElement).value).toBe('')
  act(() => search.focus())
  expect(screen.queryByRole('dialog')).toBeNull()
  fireEvent.keyDown(search, { key: '/' })
  expect(screen.getByRole('combobox', { name: 'Search apps' })).toBe(document.activeElement)
  fireEvent.click(start)
  expect(screen.queryByRole('listbox')).toBeNull()
  expect(screen.getByRole('searchbox')).toBe(document.activeElement)
  fireEvent.click(start)
  expect(screen.queryByRole('dialog')).toBeNull()
})
