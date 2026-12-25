import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { registry } from '../../../../desktop/registry'
import { AuthenticatedDesktop } from '../../../../session/ServerDesktop'
import { themeName, wallpaperName, type Theme, type Wallpaper } from '../../../../desktop/preferences'
import type { DesktopLayout } from '../../../../desktop/layout'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  sessionStorage.clear()
})

function account() {
  let saved: DesktopLayout = { version: 1, revision: 0, windows: [], preferences: { wallpaper: 'iris' } }
  vi.stubGlobal('fetch', vi.fn(async (url: string, init: RequestInit) => {
    if (url === '/api/v1/session') return Response.json({ user: 'robin', csrf: 'sample', remainingMs: 1800000 })
    if (url === '/api/v1/access') return Response.json({ user: 'robin', folders: [], users: [], groups: [], revision: 1 })
    if (url !== '/api/v1/desktop/layout') return new Response(null, { status: 403 })
    if (init.method === 'PUT') saved = JSON.parse(String(init.body))
    return Response.json(saved)
  }))
  return () => saved.preferences
}

const desktop = () => render(<AuthenticatedDesktop apps={registry.apps} />)

it('shares the wallpaper across windows and reloads through the account layout', async () => {
  const preferences = account()
  const wallpaper = () => screen.getByRole('main').dataset.wallpaper
  const view = desktop()
  fireEvent.click(await screen.findByLabelText('Open Settings'))
  await screen.findByLabelText('Groups')
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'wallpaper' } })
  fireEvent.click(screen.getByRole('button', { name: 'Personalization' }))
  expect(wallpaper()).toBe('iris')
  fireEvent.click(screen.getByRole('radio', { name: 'Tide' }))
  expect(wallpaper()).toBe('tide')
  await waitFor(() => expect(preferences()?.wallpaper).toBe('tide'))
  view.unmount()
  desktop()
  await screen.findByLabelText('Open Settings')
  expect(wallpaper()).toBe('tide')
  await screen.findByLabelText('Groups')
  fireEvent.click(screen.getByRole('button', { name: 'Personalization' }))
  fireEvent.click(screen.getByRole('button', { name: 'Restore default' }))
  expect(wallpaper()).toBe('lake')
  await waitFor(() => expect(preferences()?.wallpaper).toBe('lake'))
})

it('switches themes in place, keeps focus and unsaved work, and restores the account choice', async () => {
  const preferences = account()
  const root = document.documentElement
  const view = desktop()
  fireEvent.click(await screen.findByLabelText('Open Notes'))
  const editor = await screen.findByLabelText<HTMLTextAreaElement>('Note text')
  fireEvent.change(editor, { target: { value: 'sample draft' } })
  fireEvent.click(screen.getByLabelText('Open Settings'))
  await screen.findByLabelText('Groups')
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'dark mode' } })
  fireEvent.click(screen.getByRole('button', { name: 'Personalization' }))
  expect(root.dataset.theme).toBe('light')
  const dark = screen.getByRole('radio', { name: 'Dark' })
  dark.focus()
  fireEvent.click(dark)
  expect(root.dataset.theme).toBe('dark')
  expect(document.activeElement).toBe(dark)
  expect(screen.getByLabelText('Note text')).toBe(editor)
  expect(editor.value).toBe('sample draft')
  fireEvent.click(screen.getByRole('radio', { name: 'Tide' }))
  await waitFor(() => expect(preferences()).toEqual({ wallpaper: 'tide', theme: 'dark' }))
  view.unmount()
  expect(root.dataset.theme).toBeUndefined()
  desktop()
  await screen.findByLabelText('Groups')
  expect(root.dataset.theme).toBe('dark')
  fireEvent.click(screen.getByRole('button', { name: 'Personalization' }))
  expect(screen.getByRole('radio', { name: 'Dark', checked: true })).toBeTruthy()
  fireEvent.click(screen.getByRole('radio', { name: 'Light' }))
  expect(root.dataset.theme).toBe('light')
  await waitFor(() => expect(preferences()).toEqual({ wallpaper: 'tide', theme: 'light' }))
})

it('defaults to light for older layouts and unavailable themes', () => {
  expect(themeName()).toBe('light')
  expect(themeName('missing' as Theme)).toBe('light')
})

it('falls back to the bundled lake when a background is unavailable', () => {
  expect(wallpaperName('missing' as Wallpaper)).toBe('lake')
  expect(wallpaperName()).toBe('lake')
})
