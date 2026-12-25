import { useContext } from 'react'
import { Language } from '../../i18n'
import { documentKind } from './formats'
import { messages } from './messages'
import { PdfViewer } from './PdfViewer'

export function DocumentViewer({ name, bytes }: { name: string, bytes: ArrayBuffer }) {
  const t = messages.get(useContext(Language))
  const kind = documentKind(name)
  if (kind === 'pdf') return <PdfViewer name={name} bytes={bytes} />
  if (kind) {
    try {
      const text = new TextDecoder('utf-8', { fatal: true }).decode(bytes)
      if (!text.includes('\0')) return <pre>{text}</pre>
    } catch {
      // The decoder rejects invalid UTF-8. Never fall back to interpreting markup.
    }
  }
  return <p role="alert">{t.invalidText}</p>
}
