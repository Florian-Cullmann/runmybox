import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { DocumentViewer } from './DocumentViewer'
import { documentKind } from './formats'

const pdf = vi.hoisted(() => ({
  getDocument: vi.fn(),
  GlobalWorkerOptions: { workerSrc: '' },
}))
vi.mock('pdfjs-dist', () => pdf)

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

it.each(['survey.TXT', 'survey.csv'])('renders %s as literal UTF-8 text', name => {
  const text = '<img src="remote">,水'
  render(<DocumentViewer name={name} bytes={new TextEncoder().encode(text).buffer} />)
  expect(screen.getByText(text).tagName).toBe('PRE')
  expect(screen.queryByRole('img')).toBeNull()
  expect(pdf.getDocument).not.toHaveBeenCalled()
})

it('rejects invalid text and unrelated extensions', () => {
  expect(documentKind('notes.pdf.html')).toBeUndefined()
  render(<DocumentViewer name="notes.txt" bytes={new Uint8Array([0xff]).buffer} />)
  expect(screen.getByRole('alert').textContent).toContain('UTF-8')
})

it('renders individual PDF pages, bounds canvas size and releases the worker on close', async () => {
  const destroy = vi.fn()
  const getPage = vi.fn(async () => ({
    getViewport: ({ scale }: { scale: number }) => ({ width: 3000 * scale, height: 6000 * scale }),
    render: () => ({ promise: Promise.resolve(), cancel: vi.fn() }),
    cleanup: vi.fn(),
  }))
  pdf.getDocument.mockReturnValue({ promise: Promise.resolve({ numPages: 2, getPage }), destroy })
  const view = render(<DocumentViewer name="survey.PDF" bytes={new ArrayBuffer(16)} />)
  const first = await screen.findByRole<HTMLCanvasElement>('img', { name: /Page 1/ })
  expect([first.width, first.height]).toEqual([900, 1800])
  expect(pdf.getDocument).toHaveBeenCalledWith(expect.objectContaining({ data: expect.any(ArrayBuffer), isEvalSupported: false }))
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Previous page' }).disabled).toBe(true)
  fireEvent.click(screen.getByRole('button', { name: 'Next page' }))
  await screen.findByRole('img', { name: /Page 2/ })
  expect(getPage.mock.calls).toEqual([[1], [2]])
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Next page' }).disabled).toBe(true)
  view.unmount()
  expect(destroy).toHaveBeenCalledOnce()
})

it('shows a safe PDF error without passing document details through', async () => {
  pdf.getDocument.mockImplementation(() => { throw new Error('private details') })
  render(<DocumentViewer name="broken.pdf" bytes={new ArrayBuffer(0)} />)
  await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('PDF'))
  expect(document.body.textContent).not.toContain('private details')
})
