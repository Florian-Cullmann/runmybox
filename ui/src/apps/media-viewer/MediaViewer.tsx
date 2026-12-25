import { useCallback, useContext, useState } from 'react'
import { Language } from '../../i18n'
import { mediaFormat, matchesFormat } from './formats'
import { messages } from './messages'
import styles from './MediaViewer.module.css'

export function MediaViewer({ name, bytes }: { name: string, bytes: ArrayBuffer }) {
  const t = messages.get(useContext(Language))
  const format = mediaFormat(name)
  const [failed, setFailed] = useState(false)
  const attach = useCallback((element: HTMLImageElement | HTMLMediaElement | null) => {
    if (!element || !format) return
    const url = URL.createObjectURL(new Blob([bytes], { type: format.type }))
    element.src = url
    return () => {
      if (element instanceof HTMLMediaElement) {
        element.pause()
        element.removeAttribute('src')
        element.load()
      }
      URL.revokeObjectURL(url)
    }
  }, [bytes, format])

  if (!format || failed || !matchesFormat(bytes, format.type)) {
    return <p role="alert">{format?.kind === 'image' ? t.invalidImage : t.cannotPlay}</p>
  }
  const props = { ref: attach, onError: () => setFailed(true), className: styles.media }
  if (format.kind === 'image') return <img {...props} alt={name} />
  const Player = format.kind
  return <Player {...props} aria-label={name} controls playsInline preload="metadata" />
}
