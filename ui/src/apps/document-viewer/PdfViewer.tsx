import { useContext, useEffect, useRef, useState } from 'react'
import type { PDFDocumentLoadingTask, PDFDocumentProxy, RenderTask } from 'pdfjs-dist'
import workerURL from 'pdfjs-dist/build/pdf.worker.min.mjs?url'
import { Language } from '../../i18n'
import { messages } from './messages'
import styles from './PdfViewer.module.css'

export function PdfViewer({ name, bytes }: { name: string, bytes: ArrayBuffer }) {
  const t = messages.get(useContext(Language))
  const [pdf, setPdf] = useState<PDFDocumentProxy>()
  const [page, setPage] = useState(1)
  const [rendered, setRendered] = useState<number>()
  const [failed, setFailed] = useState(false)
  const canvas = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    let closed = false
    let task: PDFDocumentLoadingTask | undefined
    async function open() {
      const { getDocument, GlobalWorkerOptions } = await import('pdfjs-dist')
      if (closed) return
      GlobalWorkerOptions.workerSrc = workerURL
      // PDF.js transfers the input to its worker. Keep the original buffer
      // usable across effect cleanup and restart in development.
      task = getDocument({
        data: bytes.slice(0), isEvalSupported: false, useWorkerFetch: false, useWasm: false,
        maxImageSize: 16_000_000, stopAtErrors: true, verbosity: 0,
      })
      const document = await task.promise
      if (!closed) setPdf(document)
    }
    open().catch(() => { if (!closed) setFailed(true) })
    return () => {
      closed = true
      void task?.destroy()
    }
  }, [bytes])

  useEffect(() => {
    if (!pdf) return
    let closed = false
    let render: RenderTask | undefined
    async function draw(document: PDFDocumentProxy) {
      const sheet = await document.getPage(page)
      const target = canvas.current
      if (closed || !target) return
      const { width, height } = sheet.getViewport({ scale: 1 })
      const viewport = sheet.getViewport({ scale: Math.min(1400 / width, 1800 / height) })
      target.width = Math.max(1, Math.round(viewport.width))
      target.height = Math.max(1, Math.round(viewport.height))
      render = sheet.render({ canvas: target, viewport })
      await render.promise
      if (!closed) setRendered(page)
      sheet.cleanup()
    }
    draw(pdf).catch(() => { if (!closed) setFailed(true) })
    return () => {
      closed = true
      render?.cancel()
    }
  }, [pdf, page])

  if (failed) return <p role="alert">{t.invalidPdf}</p>
  return <>
    {pdf && pdf.numPages > 1 && <div className={styles.pages}>
      <button aria-label={t.previous} disabled={page === 1} onClick={() => setPage(page - 1)}>‹</button>
      <span aria-live="polite">{page} / {pdf.numPages}</span>
      <button aria-label={t.next} disabled={page === pdf.numPages} onClick={() => setPage(page + 1)}>›</button>
    </div>}
    {rendered !== page && <p role="status">{t.loading}</p>}
    <canvas key={page} className={styles.sheet} ref={canvas} hidden={rendered !== page}
      role="img" aria-label={name + ' · ' + t.page.replace('{page}', String(page))} />
  </>
}
