import { StrictMode, useEffect, type ComponentType } from 'react'
import { act, cleanup, fireEvent, render, renderHook, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { Preview } from '../Preview'
import type { AppManifest, AppWindowProps, WindowServices } from './app'
import { createRegistry } from './registry'
import { useWindows } from './windows'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

const sample: AppManifest = {
  appId: 'sample', nameKey: 'name', englishName: 'Sample', icon: 'icon.svg',
  load: async () => ({ default: () => <p>Loaded</p> }),
}

function show(entries: Record<string, AppManifest>) {
  const { apps } = createRegistry(entries)
  render(<StrictMode><Preview apps={apps} /></StrictMode>)
}

function click(name: string) {
  fireEvent.click(screen.getByRole('button', { name }))
}

it('routes focus, titles, menu actions and cancellable close requests to one instance', async () => {
  let canClose = false
  const calls = new Map<string, WindowServices>()
  const live = new Set<string>()
  function Example({ windowId, focused, services }: AppWindowProps) {
    useEffect(() => {
      live.add(windowId)
      calls.set(windowId, services)
      const unsubscribe = services.onBeforeClose(() => canClose)
      services.setMenu([{ id: 'rename', label: 'Rename', run: () => services.setTitle('Renamed') }])
      return () => {
        live.delete(windowId)
        unsubscribe()
      }
    }, [services, windowId])
    return <p>{focused ? 'Active' : 'Inactive'}</p>
  }
  const load = vi.fn(async () => ({ default: Example }))
  show({ example: { ...sample, load } })
  expect(load).not.toHaveBeenCalled()
  click('Open Sample')
  await screen.findByText('Active')
  click('Open Sample')
  expect(load).toHaveBeenCalledTimes(1)
  expect(live.size).toBe(2)
  const [first, second] = calls.values()
  const one = screen.getByRole('region', { name: 'Sample 1' })
  const two = screen.getByRole('region', { name: 'Sample 2' })
  expect(within(two).getByText('Active')).toBeTruthy()
  act(() => first.requestFocus())
  expect(within(one).getByText('Active')).toBeTruthy()
  fireEvent.change(within(one).getByRole('combobox'), { target: { value: 'rename' } })
  expect(within(one).getByText('Renamed 1')).toBeTruthy()
  expect(within(two).getByText('Sample 2')).toBeTruthy()
  click('Close Renamed 1')
  expect(live.size).toBe(2)
  canClose = true
  act(() => first.requestClose())
  expect(live.size).toBe(1)
  act(() => {
    first.requestFocus()
    first.requestClose()
    first.setTitle('Late')
  })
  expect(within(two).getByText('Active')).toBeTruthy()
  act(() => second.requestClose())
  expect(live.size).toBe(0)
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Open Sample' }))
})

it('keeps an app usable when another app fails to load', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  const load = async () => { throw Error('https://demo:fake-password@example.invalid/?token=fake-key') }
  show({
    sample,
    broken: { ...sample, appId: 'broken', englishName: 'Broken', load },
  })
  click('Open Sample')
  await screen.findByText('Loaded')
  click('Open Broken')
  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toMatch(/^The app failed to load, .*reload the preview\./)
  fireEvent.click(within(alert).getByText('Technical details'))
  expect(alert.querySelector('code')?.textContent).toBe('APP_FAILED')
  expect(alert.outerHTML).not.toMatch(/fake-password|example\.invalid|fake-key/)
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  expect(alert.textContent).toContain('Die App konnte nicht geladen werden')
  click('Broken 1 schließen')
  expect(screen.getByText('Loaded')).toBeTruthy()
})

it.each(['finish', 'cancel'] as const)('closes before the empty outline fades and removes it on %s', async end => {
  show({ sample })
  click('Open Sample')
  await screen.findByText('Loaded')
  const frame = screen.getByRole('region', { name: 'Sample 1' })
  const desktop = frame.parentElement!
  const fade = new Animation()
  fade.play()
  vi.spyOn(Element.prototype, 'getAnimations').mockReturnValueOnce([fade])
  click('Close Sample 1')
  expect(frame.isConnected).toBe(false)
  expect(screen.queryByLabelText('Switch to Sample 1')).toBeNull()
  const outline = desktop.querySelector<HTMLElement>('[inert]')!
  expect(outline.childNodes).toHaveLength(0)
  expect(outline.style.cssText).toBe(frame.style.cssText)
  click('Open Sample')
  fade[end]()
  await Promise.resolve()
  expect(outline.isConnected).toBe(false)
  expect(screen.getByRole('region', { name: 'Sample 2' })).toBe(document.activeElement)
})

it('explains a denied action and falls back to English only for the missing demo label', () => {
  render(<Preview apps={[]} simulateDenied />)
  const alert = screen.getByRole('alert')
  expect(alert.textContent).toMatch(/^You only have read access here, so save the file in another folder\./)
  fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'de' } })
  expect(document.documentElement.lang).toBe('de')
  expect(document.title).toBe('RunMyBox · Lokale Vorschau')
  expect(alert.textContent).toMatch(/^Du hast hier nur Leserechte .*anderen Ordner\./)
  expect(within(alert).getByText('Simulated error')).toBeTruthy()
  fireEvent.click(within(alert).getByText('Technische Details'))
  expect(alert.querySelector('code')?.textContent).toBe('ACCESS_DENIED')
  fireEvent.change(screen.getByLabelText('Sprache'), { target: { value: 'en' } })
  expect(document.documentElement.lang).toBe('en')
  expect(within(alert).getByText('Technical details')).toBeTruthy()
})

it('does not mount an instance that closed during import', async () => {
  const mount = vi.fn(() => <p>Ready</p>)
  let finish!: (value: { default: ComponentType<AppWindowProps> }) => void
  show({ sample: { ...sample, load: () => new Promise(resolve => { finish = resolve }) } })
  click('Open Sample')
  click('Close Sample 1')
  await act(async () => finish({ default: mount }))
  expect(mount).not.toHaveBeenCalled()
  click('Open Sample')
  expect(await screen.findByText('Ready')).toBeTruthy()
  expect(screen.getByRole('region', { name: 'Sample 2' })).toBeTruthy()
})

it('keeps initial state separate from updates and discards a closed window’s snapshot', () => {
  const [app] = createRegistry({ sample }).apps
  const { result } = renderHook(useWindows)
  const initial = { version: 1, data: 'initial' }
  const snapshot = { version: 1, data: 'updated' }
  act(() => {
    result.current.open(app, initial)
    result.current.open(app)
  })
  const [first, second] = result.current.windows
  act(() => result.current.dispatch({ type: 'publish', id: first.id, snapshot }))
  expect(result.current.windows[0]).toMatchObject({ initialState: initial, snapshot })
  expect(result.current.windows[1]).toBe(second)
  act(() => {
    result.current.dispatch({ type: 'close', id: first.id })
    result.current.dispatch({ type: 'publish', id: first.id, snapshot })
  })
  expect(result.current.windows).toEqual([second])
})
