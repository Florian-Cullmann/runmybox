import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { MediaViewer } from './MediaViewer'
import { mediaFormat } from './formats'

beforeEach(() => {
  vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:local')
  vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

// Header fixtures exercise dispatch and cleanup. The guest review decodes complete files.
const wave = 'RIFFxxxxWAVEfmt \x10\0\0\0\x01' + '\0'.repeat(15)

it.each([
  ['note.JPEG', '\xff\xd8\xff', 'img', 'image/jpeg'],
  ['note.jpg', '\xff\xd8\xff', 'img', 'image/jpeg'],
  ['note.png', '\x89PNG\r\n\x1a\n', 'img', 'image/png'],
  ['note.webp', 'RIFFxxxxWEBP', 'img', 'image/webp'],
  ['note.mp3', 'ID3', 'audio', 'audio/mpeg'],
  ['note.wav', wave, 'audio', 'audio/wav'],
  ['note.MP4', 'xxxxftypisom', 'video', 'video/mp4'],
])('uses a typed local source for %s and releases it on close', (name, header, tag, type) => {
  const bytes = Uint8Array.from(header, char => char.charCodeAt(0)).buffer
  const view = render(<MediaViewer name={name} bytes={bytes} />)
  const element = view.container.querySelector(tag)!
  expect(element.getAttribute('src')).toBe('blob:local')
  expect(URL.createObjectURL).toHaveBeenCalledWith(expect.objectContaining({ type }))
  if (tag !== 'img') {
    expect(element.hasAttribute('controls')).toBe(true)
    expect(element.hasAttribute('autoplay')).toBe(false)
  }
  view.unmount()
  expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:local')
})

it('refuses active content and mismatched containers before creating a URL', () => {
  expect(mediaFormat('drawing.svg')).toBeUndefined()
  expect(mediaFormat('photo.png.html')).toBeUndefined()
  render(<MediaViewer name="drawing.png" bytes={new TextEncoder().encode('<svg />').buffer} />)
  expect(screen.getByRole('alert').textContent).toContain('JPEG')
  expect(URL.createObjectURL).not.toHaveBeenCalled()
})

it('drops an unplayable source and offers supported alternatives', () => {
  render(<MediaViewer name="clip.mp4" bytes={new TextEncoder().encode('xxxxftypisom').buffer} />)
  fireEvent.error(screen.getByLabelText('clip.mp4'))
  expect(screen.getByRole('alert').textContent).toContain('H.264')
  expect(screen.queryByLabelText('clip.mp4')).toBeNull()
  expect(URL.revokeObjectURL).toHaveBeenCalledOnce()
})
