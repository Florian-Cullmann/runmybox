import { useContext, useEffect, useEffectEvent, useState } from 'react'
import type { WindowServices } from '../../desktop/app'
import { Language } from '../../i18n'
import { failure, invalidText, syncShared, type Failure, type SharedState, type SharedUpdate } from './api'
import { messages } from './messages'
import styles from './Window.module.css'

interface View {
  remote: SharedState
  text: string
  pending: boolean
  conflict: boolean
  stale?: boolean
}

function receive(previous: View | undefined, remote: SharedState, conflict: boolean, update?: SharedUpdate): View {
  const savedChanged = remote.savedConflict !== undefined
  if (previous) {
    // Polls still check access during comparison. Keep the displayed revisions
    // fixed so a resolution can never accept an unseen change.
    if (!update && previous.conflict && (previous.text !== remote.text || savedChanged)) return previous
    if (previous.pending && !conflict && update?.action === 'edit' && previous.text !== update.text) {
      // More typing while the server acknowledged an earlier keystroke.
      return { ...previous, remote }
    }
    if ((previous.pending || conflict) && previous.text !== remote.text) {
      return { remote, text: previous.text, pending: true, conflict: true, stale: update?.action === 'resolve' }
    }
  }
  return { remote, text: remote.text, pending: false, conflict: savedChanged }
}

export function SharedEditor({ id, token, services, deny, leave }: {
  id: string, token: string, services: WindowServices, deny(): void, leave(): void
}) {
  const t = messages.get(useContext(Language))
  const [view, setView] = useState<View>()
  const [command, setCommand] = useState<SharedUpdate>()
  const [error, setError] = useState<Failure>()
  const invalid = view && invalidText(view.text)
  const pending = !!view?.pending || !!command
  const blocked = error === 'unsupported' || error === 'storageFull'

  const sync = useEffectEvent(async (signal: AbortSignal) => {
    const update = command ?? (view?.pending && !view.conflict && !invalid && !blocked ? {
      action: 'edit', revision: view.remote.revision, fileRevision: view.remote.fileRevision, text: view.text,
    } as const : undefined)
    try {
      const result = await syncShared(id, token, signal, view?.remote, update)
      if (signal.aborted) return
      if (result) setView(previous => receive(previous, result.state, result.conflict, update))
      if (!blocked || update || !view) setError(undefined)
    } catch (reason) {
      if (signal.aborted) return
      const issue = failure(reason)
      if (issue === 'denied') deny()
      else setError(issue)
    }
  })

  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function run() {
      await sync(controller.signal)
      if (controller.signal.aborted) return
      if (command) setCommand(undefined)
      else timer = window.setTimeout(run, 400)
    }
    void run()
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [id, token, command])

  useEffect(() => services.onBeforeClose(() => !pending || confirm(t.closePending)), [services, pending, t.closePending])

  const remote = view?.remote
  return <>
    <header className={styles.toolbar}>
      <button disabled={!!command} onClick={() => { if (!pending || confirm(t.closePending)) leave() }}>{t.leave}</button>
      <strong>{remote?.name}</strong>
      {remote && !view.conflict && <button className={styles.primary} disabled={pending || !remote.unsaved || !!error}
        onClick={() => setCommand({ action: 'save', revision: remote.revision, fileRevision: remote.fileRevision })}>
        {t.saveShared}
      </button>}
    </header>
    <div role="status" className={styles.status}>
      <span className={styles.mode + ' ' + styles.together}>{t.sharedMode}</span>
      {error === 'unavailable' ? t.offline : !view ? t.loading : command ? t.sending : view.conflict ? t.review : view.pending ? t.sharing :
        view.remote.unsaved ? t.shared : t.savedVersion}
    </div>
    {invalid ? <p role="alert">{t.unsupported}</p> : error && <div role="alert">
      {error === 'unavailable' ? t.reconnecting : error === 'storageFull' ? t.sharedFull : t[error]}
      {blocked && <button onClick={() => setError(undefined)}>{t.retry}</button>}
    </div>}
    {view && <div className={view.conflict ? styles.conflict : styles.live}>
      {view.conflict ? <>
        {view.stale && <p role="alert">{t.reviewAgain}</p>}
        <p>{view.remote.savedConflict !== undefined ? t.fileConflict : t.liveConflict}</p>
        {view.remote.savedConflict !== undefined && <label>{t.savedVersion}<textarea readOnly value={view.remote.savedConflict} /></label>}
        <label>{t.sharedText}<textarea readOnly value={view.remote.text} /></label>
        <span>{t.yourText}</span>
      </> : <p>{t.visibility}</p>}
      <textarea className={styles.text} aria-label={view.conflict ? t.yourText : t.sharedText} spellCheck={false}
        readOnly={!!command} value={view.text} onChange={event => {
          const text = event.currentTarget.value
          setView(previous => previous && { ...previous, text, pending: true, stale: false })
          if (blocked) setError(undefined)
        }} />
      {view.conflict && <div className={styles.toolbar}>
        <button className={styles.primary} disabled={!!command || invalid || !!error} onClick={() => setCommand({
          action: 'resolve', revision: view.remote.revision, fileRevision: view.remote.fileRevision, text: view.text,
        })}>{t.resolve}</button>
        {view.remote.savedConflict === undefined && <button disabled={!!command} onClick={() => {
          if (confirm(t.dropConfirm)) setView({ remote: view.remote, text: view.remote.text, pending: false, conflict: false })
        }}>{t.useShared}</button>}
      </div>}
    </div>}
  </>
}
