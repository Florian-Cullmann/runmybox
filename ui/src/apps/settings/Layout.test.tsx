import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Layout, type SettingsModule } from './Layout'

afterEach(cleanup)

it('routes between independent sections and blocks search and navigation while a change is pending', () => {
  const modules: Record<string, SettingsModule> = {
    './first/module.ts': { title: () => 'First', icon: '', Panel: () => null },
    './second/module.ts': { title: () => 'Second', icon: '', Panel: () => null },
  }
  const props = {
    modules, active: './first/module.ts', select: vi.fn(), overview: vi.fn(),
    links: [], children: null,
  }
  const { rerender } = render(<Layout {...props} locked={false} />)
  const search = screen.getByRole<HTMLInputElement>('searchbox')
  const first = screen.getByRole('button', { name: 'First' })
  const second = screen.getByRole('button', { name: 'Second' })
  fireEvent.click(first)
  expect(props.overview).toHaveBeenCalledOnce()
  fireEvent.keyDown(first, { key: 'ArrowDown' })
  expect(document.activeElement).toBe(second)
  fireEvent.keyDown(second, { key: 'Escape' })
  expect(document.activeElement).toBe(search)
  fireEvent.change(search, { target: { value: 'second' } })
  fireEvent.keyDown(search, { key: 'Enter' })
  expect(props.select).toHaveBeenCalledWith('./second/module.ts')
  rerender(<Layout {...props} locked />)
  expect(search.disabled).toBe(true)
  fireEvent.click(screen.getByRole('button', { name: 'Second' }))
  expect(props.select).toHaveBeenCalledOnce()
})
