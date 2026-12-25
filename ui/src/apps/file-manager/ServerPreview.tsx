import { useContext, useEffect, useState } from 'react'
import { PhoneView } from '../../desktop/phone/view'
import { Language } from '../../i18n'
import { DocumentViewer } from '../document-viewer/DocumentViewer'
import { documentKind } from '../document-viewer/formats'
import { MediaViewer } from '../media-viewer/MediaViewer'
import { Icon } from './Icon'
import { messages } from './messages'
import { problem, readPreview, type FileProblem } from './server'
import type { Entry } from './workspace'
import styles from './Window.module.css'

interface Result {
  item: Entry
  content: ArrayBuffer | FileProblem
}

export function ServerPreview({ item, token }: { item: Entry, token: string }) {
  const t = messages.get(useContext(Language))
  const phone = useContext(PhoneView)
  const [expanded, setExpanded] = useState(false)
  const [result, setResult] = useState<Result>()
  const supported = item.kind !== 'folder' && item.kind !== 'binary'

  useEffect(() => {
    if (!supported) return
    const controller = new AbortController()
    const { signal } = controller
    readPreview(item, token, signal).then(content => {
      if (!signal.aborted) setResult({ item, content })
    }, reason => {
      if (!signal.aborted) setResult({ item, content: problem(reason) })
    })
    return () => controller.abort()
  }, [item, token, supported])

  if (item.kind === 'folder') return <p>{t.select}</p>
  if (!supported) return <><strong>{item.name}</strong><p>{t.unsupported}</p></>
  if (result?.item !== item) return <p role="status">{t.loading}</p>
  if (typeof result.content === 'string') return <p role="alert">{t[result.content]}</p>

  const Viewer = documentKind(item.name) ? DocumentViewer : MediaViewer
  const label = expanded ? t.reducePreview : t.expandPreview
  return <>
    <div className={styles.previewTitle} data-expanded={expanded && !phone}>
      <strong title={item.name}>{item.name}</strong>
      {!phone && <button aria-label={label} title={label} onClick={() => setExpanded(!expanded)}>
        <Icon name={expanded ? 'reduce' : 'expand'} />
      </button>}
    </div>
    <Viewer name={item.name} bytes={result.content} />
  </>
}
