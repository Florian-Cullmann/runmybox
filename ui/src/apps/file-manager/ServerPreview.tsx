import { useContext, useEffect, useState } from 'react'
import { Language } from '../../i18n'
import { messages } from './messages'
import { problem, readPreview, type FileProblem } from './server'
import type { Entry } from './workspace'

interface Preview {
  text?: string
  image?: string
  error?: FileProblem | 'unavailable'
}

export function ServerPreview({ item, token }: { item: Entry, token: string }) {
  const t = messages.get(useContext(Language))
  const [content, setContent] = useState<Preview>()

  useEffect(() => {
    if (item.kind === 'folder' || item.kind === 'binary') return
    const controller = new AbortController()
    const { signal } = controller
    readPreview(item, token, signal).then(bytes => {
      if (signal.aborted) return
      if (item.kind === 'image') {
        // Only raster types get an image URL. Never embed markup from a share.
        const type = /\.png$/i.test(item.name) ? 'image/png' : /\.webp$/i.test(item.name) ? 'image/webp' : 'image/jpeg'
        const reader = new FileReader()
        reader.onload = () => { if (!signal.aborted) setContent({ image: String(reader.result) }) }
        reader.onerror = () => { if (!signal.aborted) setContent({ error: 'unavailable' }) }
        reader.readAsDataURL(new Blob([bytes], { type }))
      } else {
        try {
          setContent({ text: new TextDecoder('utf-8', { fatal: true }).decode(bytes) })
        } catch {
          setContent({ error: 'unavailable' })
        }
      }
    }, error => { if (!signal.aborted) setContent({ error: problem(error) }) })
    return () => controller.abort()
  }, [item, token])

  if (item.kind === 'folder' || item.kind === 'binary') return <p>{t.unavailable}</p>
  if (!content) return <p role="status">{t.loading}</p>
  if (content.error) return <p role="alert">{t[content.error]}</p>
  if (content.image) return <img src={content.image} alt={item.name} onError={() => setContent({ error: 'unavailable' })} />
  return <pre>{content.text}</pre>
}
