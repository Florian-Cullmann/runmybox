import { renderToStaticMarkup } from 'react-dom/server'
import { Page } from './Window'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { Preview } from '../../Preview'
import { registry } from '../../desktop/registry'
import { address, navigate } from './navigation'

afterEach(() => {
  cleanup()
})

it.each(['javascript:void(0)', 'data:text/plain,test', 'file:///example', 'https://user:example@site.invalid/',
  'not a URL', location.origin + '/'])('refuses unsupported addresses %s', value => {
  expect(address(value, location.origin)).toBeUndefined()
})

it('validates explicit web addresses and discards forward history on a new branch', () => {
  const page = address(' https://example.invalid/path?q=1 ', location.origin)
  expect(page).toBe('https://example.invalid/path?q=1')
  const home = { pages: [''], position: 0 }
  const first = navigate(home, page!)
  const second = navigate(first, 'https://second.invalid/')
  const back = navigate(second, -1)
  expect(navigate(back, 1)).toEqual(second)
  expect(navigate(back, 'https://third.invalid/').pages).not.toContain('https://second.invalid/')
})

it('limits embedded content and keeps the separate tab option visible', () => {
  // Check markup without issuing any network request. Safari exercises real frames.
  const markup = renderToStaticMarkup(<Page current="https://example.invalid/" focused />)
  expect(markup).toContain('sandbox=""')
  expect(markup.toLowerCase()).toContain('referrerpolicy="no-referrer"')
  expect(markup).toContain('target="_blank"')
  expect(markup).toContain('rel="noopener noreferrer"')
})

it('isolates navigation, handles blocked content and rejects invalid requests without navigating', async () => {
  render(<Preview apps={registry.apps} />)
  const open = screen.getByLabelText('Open Browser')
  fireEvent.click(open)
  fireEvent.click(await screen.findByText('Standalone page'))
  const first = within(screen.getByRole('region', { name: 'Browser 1' }))
  expect(first.queryByTitle('Requested page')).toBeNull()
  expect(first.getByRole('link').getAttribute('rel')).toBe('noopener noreferrer')
  fireEvent.click(open)
  const second = within(screen.getByRole('region', { name: 'Browser 2' }))
  const input = second.getByLabelText('Web address')
  fireEvent.change(input, { target: { value: 'javascript:void(0)' } })
  fireEvent.click(second.getByLabelText('Go'))
  expect(second.getByRole('alert').textContent).toContain('unsupported')
  expect(second.queryByTitle('Requested page')).toBeNull()
  fireEvent.click(second.getByText('Standalone page'))
  fireEvent.click(second.getByLabelText('Back'))
  expect(second.getByText('Sample pages')).toBeTruthy()
  expect(first.getByRole('link')).toBeTruthy()
  fireEvent.click(second.getByLabelText('Forward'))
  expect(second.getByRole('link')).toBeTruthy()
})
