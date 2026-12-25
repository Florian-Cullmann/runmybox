import { useContext, useId, useLayoutEffect, useRef, useState } from 'react'
import { createMessages, Language } from '../../../i18n'
import { Icon } from '../Icon'
import { messages } from '../messages'
import { problem, refreshFiles, request, type FileProblem, type UndoOffer } from '../server'
import { canPick, canReceive } from '../transfer'
import type { Entry } from '../workspace'
import styles from '../Window.module.css'
import english from './locales/en.json'
import actions from './FileActions.module.css'

export const actionMessages = createMessages(english, import.meta.glob('./locales/*.json', { eager: true, import: 'default' }))

export type ActionProblem = FileProblem | 'zipInvalid' | 'zipConflict' | 'undoRefused' | 'deleteRefused'
export type ActionNotice = 'zipCreated' | 'zipExtracted' | 'undone' | 'deleted'
type Review = { token: string, path: string, shared: boolean }
type Dialog = { mode: 'create' | 'extract', items: Entry[], folder: Entry } | { mode: 'delete', review: Review }

export function useFileActions(token: string | undefined, finish: (error?: ActionProblem, notice?: ActionNotice) => void) {
  const language = useContext(Language)
  const t = actionMessages.get(language)
  const common = messages.get(language)
  const [dialog, setDialog] = useState<Dialog>()
  const [busy, setBusy] = useState(false)
  const title = useId()
  const description = useId()
  const cancel = useRef<HTMLButtonElement>(null)
  const input = useRef<HTMLInputElement>(null)

  useLayoutEffect(() => {
    if (dialog?.mode === 'delete') cancel.current?.focus()
    else if (dialog) {
      input.current?.focus()
      const field = input.current
      if (field) field.setSelectionRange(0, field.value.length - (dialog.mode === 'create' ? 4 : 0))
    }
  }, [dialog])

  async function send(path: string, body: object, notice?: ActionNotice) {
    if (busy || !token) return
    setBusy(true)
    try {
      const response = await request('files/' + path, token, AbortSignal.timeout(10000), body)
      if (path === 'delete/review') {
        setDialog({ mode: 'delete', review: await response.json() })
        return
      }
      setDialog(undefined)
      finish(undefined, notice)
    } catch (error) {
      setDialog(undefined)
      const code = problem(error)
      if (code === 'fileConflict') {
        finish(path === 'undo' ? 'undoRefused' : path === 'archive' ? 'zipConflict' : 'deleteRefused')
      } else {
        finish(path === 'archive' && code === 'invalid' ? 'zipInvalid' : code)
      }
    } finally {
      setBusy(false)
      if (path !== 'delete/review' && path !== 'delete/cancel') refreshFiles()
    }
  }

  function buttons(items: Entry[], folder: Entry, undo: UndoOffer | undefined, disabled: boolean) {
    const single = items.length === 1 ? items[0] : undefined
    const archive = !disabled && canReceive(folder, true) && canPick(items, 'copy', true)
    const undoLabel = undo?.kind === 'move' ? t.undoMove : t.undoRename
    return <>
      <button aria-label={t.createZIP} title={t.createZIP} disabled={!archive}
        onClick={() => setDialog({ mode: 'create', items, folder })}>
        <Icon name="archive" /><span>{t.createZIP}</span>
      </button>
      {single && single.kind !== 'folder' && /\.zip$/i.test(single.name) &&
        <button aria-label={t.extractZIP} title={t.extractZIP} disabled={!archive}
          onClick={() => setDialog({ mode: 'extract', items, folder })}><Icon name="extract" /><span>{t.extractZIP}</span></button>}
      <button aria-label={t.deleteFile} title={t.deleteFile} disabled={disabled || !single?.server?.canRename}
        onClick={() => {
          if (!single?.server) return
          const { share, folder, revision } = single.server
          void send('delete/review', { share, folder, revision, id: single.id, name: single.name })
        }}><Icon name="trash" /></button>
      {undo && <button aria-label={undoLabel} title={undoLabel} disabled={disabled}
        onClick={() => void send('undo', { token: undo.token }, 'undone')}><Icon name="undo" /></button>}
    </>
  }

  function dismiss() {
    if (busy) return
    if (dialog?.mode === 'delete') {
      void send('delete/cancel', { token: dialog.review.token })
    } else {
      setDialog(undefined)
      finish()
    }
  }

  function content(dialog: Dialog) {
    if (dialog.mode === 'delete') {
      const { review } = dialog
      return <div role="alertdialog" aria-labelledby={title} aria-describedby={description}
        className={styles.rename + ' ' + actions.confirmation}>
        <h3 id={title}><Icon name="trash" />{t.deleteTitle}</h3>
        <section id={description}>
          <strong>{review.path}</strong>
          <p>{review.shared ? t.deleteShared : t.deletePrivate}</p>
        </section>
        <div>
          <button ref={cancel} disabled={busy} onClick={dismiss}>{common.cancel}</button>
          <button className={actions.remove} disabled={busy}
            onClick={() => void send('delete/confirm', { token: review.token }, 'deleted')}>{t.deletePermanently}</button>
        </div>
      </div>
    }
    const { items, folder, mode } = dialog
    const extract = mode === 'extract'
    const label = extract ? t.extractZIP : t.createZIP
    const suffix = extract ? t.extractSuffix : '.zip'
    const base = extract ? items[0].name.slice(0, -4) : items.length === 1 ? items[0].name : t.archiveBase
    return <form className={styles.rename} role="dialog" aria-labelledby={title} onSubmit={event => {
      event.preventDefault()
      const { share, folder: id } = folder.server!
      void send('archive', {
        mode, name: input.current!.value, location: { share, folder: id },
        items: items.map(item => ({ name: item.name, revision: item.server!.revision })),
      }, extract ? 'zipExtracted' : 'zipCreated')
    }}>
      <h3 id={title}><Icon name={extract ? 'extract' : 'archive'} />{label}</h3>
      <input ref={input} required maxLength={120} disabled={busy} autoCapitalize="none" autoCorrect="off" spellCheck={false}
        aria-label={extract ? t.folderName : t.archiveName} defaultValue={base.slice(0, 120 - suffix.length) + suffix} />
      <div>
        <button type="button" disabled={busy} onClick={dismiss}>{common.cancel}</button>
        <button type="submit" disabled={busy}>{label}</button>
      </div>
    </form>
  }

  return {
    buttons,
    modal: !!dialog || busy,
    overlay: dialog && <div className={styles.overlay} onKeyDown={event => {
      if (event.key === 'Escape') {
        event.preventDefault()
        dismiss()
      }
    }}>{content(dialog)}</div>,
  }
}
