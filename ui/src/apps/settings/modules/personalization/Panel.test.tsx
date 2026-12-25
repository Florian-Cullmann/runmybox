import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { registry } from '../../../../desktop/registry'
import { AuthenticatedDesktop } from '../../../../session/ServerDesktop'
import { wallpaperName, type Wallpaper } from '../../../../desktop/preferences'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  sessionStorage.clear()
})

it('shares the wallpaper across windows and reloads through the account layout', async () => {
  let saved = { version: 1, revision: 0, windows: [], preferences: { wallpaper: 'iris' } }
  vi.stubGlobal('fetch', vi.fn(async (url: string, init: RequestInit) => {
    if (url === '/api/v1/session') return Response.json({ user: 'robin', csrf: 'sample', remainingMs: 1800000 })
    if (url === '/api/v1/access') return Response.json({ user: 'robin', folders: [], users: [], groups: [], revision: 1 })
    if (url !== '/api/v1/desktop/layout') return new Response(null, { status: 403 })
    if (init.method === 'PUT') saved = JSON.parse(String(init.body))
    return Response.json(saved)
  }))
  const desktop = () => render(<AuthenticatedDesktop apps={registry.apps} />)
  const wallpaper = () => screen.getByRole('main').dataset.wallpaper
  const view = desktop()
  fireEvent.click(await screen.findByLabelText('Open Settings'))
  await screen.findByLabelText('Groups')
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'wallpaper' } })
  fireEvent.click(screen.getByRole('button', { name: 'Personalization' }))
  expect(wallpaper()).toBe('iris')
  fireEvent.click(screen.getByRole('radio', { name: 'Tide' }))
  expect(wallpaper()).toBe('tide')
  await waitFor(() => expect(saved.preferences.wallpaper).toBe('tide'))
  view.unmount()
  desktop()
  await screen.findByLabelText('Open Settings')
  expect(wallpaper()).toBe('tide')
  await screen.findByLabelText('Groups')
  fireEvent.click(screen.getByRole('button', { name: 'Personalization' }))
  fireEvent.click(screen.getByRole('button', { name: 'Restore default' }))
  expect(wallpaper()).toBe('lake')
  await waitFor(() => expect(saved.preferences.wallpaper).toBe('lake'))
})

it('falls back to the bundled lake when a background is unavailable', () => {
  expect(wallpaperName('missing' as Wallpaper)).toBe('lake')
  expect(wallpaperName()).toBe('lake')
})
