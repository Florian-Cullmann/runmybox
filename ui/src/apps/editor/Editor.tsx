import { useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { WindowServices } from '../../desktop/app'
import { Language } from '../../i18n'
import { failure, invalidText, updateDocument, type Buffer, type DocumentState, type Draft, type Failure, type Update } from './api'
import { messages } from './messages'
import styles from './Window.module.css'

const checkpointDelay = 600

type Checkpoint = Extract<Update, { action: 'checkpoint' }>

type Edit = {
  base: string
  acknowledged?: Draft
  original: string
  buffer: Buffer
}

function editState(state: DocumentState): Edit {
  const draft = state.drafts.length === 1 ? state.drafts[0] : undefined
  return {
    base: draft?.fileRevision ?? state.fileRevision,
    acknowledged: draft,
    original: state.saved,
    buffer: draft ?? { text: state.saved, cursor: 0 },
  }
}

export function Editor({ id, initial, token, focused, services, back, deny, join }: {
  id: string, initial: DocumentState, token: string, focused: boolean, services: WindowServices, back(): void, deny(): void, join(): void
}) {
  const t = messages.get(useContext(Language))
  const [state, setState] = useState(initial)
  const [edit, setEdit] = useState(() => editState(initial))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Failure | 'versionsChanged'>()
  const [reset, setReset] = useState(0)
  const [saved, setSaved] = useState(false)
  const [version, setVersion] = useState('')
  const input = useRef<HTMLTextAreaElement>(null)
  const lifetime = useRef<AbortController>(null)
  const sending = useRef(false)
  const unconfirmed = useRef<Checkpoint>(undefined)
  const { acknowledged, buffer } = edit
  const pending = buffer.text !== (acknowledged?.text ?? edit.original) ||
    !!acknowledged && buffer.cursor !== acknowledged.cursor || !!unconfirmed.current
  const conflicted = state.drafts.length > 1 || state.drafts.some(draft => draft.fileRevision !== state.fileRevision)
  const invalid = invalidText(buffer.text)

  useEffect(() => {
    const controller = new AbortController()
    lifetime.current = controller
    return () => controller.abort()
  }, [])

  useLayoutEffect(() => {
    if (!input.current) return
    input.current.setSelectionRange(buffer.cursor, buffer.cursor)
    if (focused && document.activeElement?.contains(input.current)) input.current.focus()
  // Selection updates from typing already live in the textarea.
  }, [reset, conflicted])

  useEffect(() => services.onBeforeClose(() => !pending || confirm(t.closePending)), [services, pending, t.closePending])

  function change(target: HTMLTextAreaElement) {
    const next = { text: target.value, cursor: target.selectionEnd }
    if (buffer.text === next.text && buffer.cursor === next.cursor) return
    setEdit(previous => ({ ...previous, buffer: next }))
    if (error === 'unsupported' || error === 'versionsChanged') setError(undefined)
    if (buffer.text !== next.text) setSaved(false)
  }

  const send = useCallback(async (update: Update) => {
    const signal = lifetime.current?.signal
    if (!signal || signal.aborted || sending.current) return
    sending.current = true
    setBusy(true)
    setError(undefined)
    try {
      const result = await updateDocument(id, token, signal, update)
      if (signal.aborted) return
      setState(result.state)
      if (update.action === 'checkpoint') {
        const draft = result.state.drafts.find(draft => draft.revision === update.draft.revision)
        if (!draft) throw new Error('Missing acknowledgment')
        unconfirmed.current = undefined
        setEdit(previous => ({ ...previous, acknowledged: draft }))
      } else {
        setEdit(previous => {
          const next = editState(result.state)
          if (!result.conflict && update.action === 'save') next.buffer.cursor = previous.buffer.cursor
          return next
        })
        setReset(value => value + 1)
        setVersion('')
        setSaved(!result.conflict && update.action === 'save')
        if (result.conflict) setError('versionsChanged')
      }
    } catch (reason) {
      if (signal.aborted) return
      const issue = failure(reason)
      if (issue === 'denied') deny()
      else {
        if (issue !== 'unavailable') unconfirmed.current = undefined
        setError(issue)
      }
    } finally {
      sending.current = false
      if (!signal.aborted) setBusy(false)
    }
  }, [deny, id, token])

  useEffect(() => {
    if (!pending || error || busy || invalid) return
    const timer = window.setTimeout(() => {
      const update = unconfirmed.current ?? {
        action: 'checkpoint', previous: acknowledged?.revision ?? '',
        draft: { ...buffer, revision: crypto.randomUUID(), fileRevision: edit.base },
      }
      unconfirmed.current = update
      void send(update)
    }, checkpointDelay)
    return () => window.clearTimeout(timer)
  }, [acknowledged, buffer, busy, edit.base, error, invalid, pending, send])

  function finish(action: 'save' | 'discard' | 'choose', previous = '') {
    if (pending || busy) return
    if (action === 'discard' && !confirm(t.discardConfirm)) return
    void send({ action, previous, fileRevision: state.fileRevision, versions: state.drafts.map(draft => draft.revision) })
  }

  const selected = state.drafts.find(draft => draft.revision === version) ?? state.drafts[0]
  return <>
    <header className={styles.toolbar}>
      <button onClick={() => { if (!pending || confirm(t.closePending)) back() }}>{t.back}</button>
      <strong>{state.name}</strong>
      {state.canCollaborate && <button disabled={pending || busy} onClick={join}>{t.join}</button>}
      {!conflicted && <button disabled={pending || busy || !acknowledged} onClick={() => finish('save')}>{t.save}</button>}
      {!!state.drafts.length && <button disabled={pending || busy} onClick={() => finish('discard')}>{t.discard}</button>}
    </header>
    <div role="status" className={styles.status}>
      {state.canCollaborate && <span className={styles.mode}>{t.privateMode}</span>}
      {pending ? t.pending : saved ? t.saved : state.drafts.length ? t.confirmed : ''}
    </div>
    {invalid ? <p role="alert">{t.unsupported}</p> : error && <div role="alert" className={styles.status}>
      {t[error]} {pending && !busy && <button onClick={() => setError(undefined)}>{t.retry}</button>}
    </div>}
    {conflicted && !pending ? <div className={styles.conflict}>
      <p>{t.conflict}</p>
      <label>{t.savedVersion}<textarea readOnly value={state.saved} /></label>
      <div className={styles.toolbar}>
        <select aria-label={t.version} value={selected.revision} onChange={event => setVersion(event.currentTarget.value)}>
          {state.drafts.map((draft, index) => <option key={draft.revision} value={draft.revision}>
            {t.draftVersion.replace('{number}', String(index + 1))}
          </option>)}
        </select>
        <button disabled={busy} onClick={() => finish('choose', selected.revision)}>{t.keep}</button>
      </div>
      <textarea aria-label={t.text} readOnly value={selected.text} />
    </div> : <textarea ref={input} className={styles.text} aria-label={t.text} value={buffer.text}
        spellCheck={false} readOnly={conflicted || busy && !unconfirmed.current} onChange={event => change(event.currentTarget)}
        onSelect={event => change(event.currentTarget)} />}
  </>
}
