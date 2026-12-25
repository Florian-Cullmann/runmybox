import { useContext, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { Language } from '../i18n'
import type { WindowSnapshot } from './app'
import type { Bounds, Size } from './bounds'
import { ContextMenu, type MenuOrigin } from './ContextMenu'
import { messages, withName } from './messages'
import { useDesktopPreferences } from './preferences'
import { appName, type RegisteredApp } from './registry'
import { moveShortcut, shortcutLayout } from './shortcutLayout'
import { asText, useTransfer } from './transfer'
import styles from './Shortcuts.module.css'

interface ShortcutProps {
  apps: readonly RegisteredApp[]
  area: Size
  reserved?: Bounds
  launch(app: RegisteredApp, button: HTMLButtonElement, initialState?: WindowSnapshot): void
  notice(kind?: 'incompatible'): void
}

interface Drag {
  pointer: number
  x: number
  y: number
  start: Bounds
}

const arrows = new Map([
  ['ArrowLeft', [-1, 0]], ['ArrowRight', [1, 0]], ['ArrowUp', [0, -1]], ['ArrowDown', [0, 1]],
])

export function Shortcuts({ apps, area, reserved, launch, notice }: ShortcutProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const transfer = useTransfer()
  const { preferences, updatePreferences } = useDesktopPreferences()
  const saved = preferences.shortcuts ?? []
  const [menu, setMenu] = useState<{ origin: MenuOrigin, app: RegisteredApp }>()
  const [draft, setDraft] = useState<{ id: string, box: Bounds, keyboard: boolean }>()
  const drag = useRef<Drag>(null)
  const suppressClick = useRef(false)
  const boxes = shortcutLayout(apps.map(app => app.appId), area, saved, reserved)
  const original = draft && boxes.get(draft.id)
  if (draft && original) boxes.set(draft.id, draft.box)
  const overflow = [...boxes.values()].some(box => box.top + box.height > area.height || box.left + box.width > area.width)

  function cancel() {
    if (drag.current) suppressClick.current = true
    drag.current = null
    setDraft(undefined)
  }

  useLayoutEffect(cancel, [area.width, area.height, reserved?.left, reserved?.top, reserved?.width, reserved?.height])
  useEffect(() => {
    function escape(event: globalThis.KeyboardEvent) {
      if (event.key === 'Escape') cancel()
    }
    window.addEventListener('keydown', escape)
    window.addEventListener('blur', cancel)
    return () => {
      window.removeEventListener('keydown', escape)
      window.removeEventListener('blur', cancel)
    }
  }, [])

  function commit(id: string, { left, top }: Bounds) {
    const start = original ?? boxes.get(id)!
    if (left !== start.left || top !== start.top) {
      updatePreferences({ shortcuts: [{ appId: id, left, top }, ...saved.filter(item => item.appId !== id)] })
    }
    cancel()
  }

  function pointer(event: PointerEvent<HTMLButtonElement>, id: string, finish: boolean) {
    const current = drag.current
    if (!current || current.pointer !== event.pointerId) return
    const dx = event.clientX - current.x
    const dy = event.clientY - current.y
    if (!suppressClick.current && Math.hypot(dx, dy) < 5) {
      if (finish) drag.current = null
      return
    }
    suppressClick.current = true
    const point = { left: current.start.left + dx, top: current.start.top + dy }
    const box = moveShortcut(boxes, id, area, point, false, reserved)
    if (finish) commit(id, box)
    else setDraft({ id, box, keyboard: false })
  }

  function startKeyboard(id: string) {
    setDraft({ id, box: boxes.get(id)!, keyboard: true })
  }

  function keys(event: KeyboardEvent<HTMLButtonElement>, app: RegisteredApp) {
    if (event.altKey || event.metaKey || event.ctrlKey || drag.current) return
    const id = app.appId
    if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
      event.preventDefault()
      const target = event.currentTarget
      const box = target.getBoundingClientRect()
      setMenu({ app, origin: { target, x: box.left + 18, y: box.bottom } })
    } else if (event.key.toLowerCase() === 'm') {
      event.preventDefault()
      startKeyboard(id)
    } else if (draft?.keyboard && draft.id === id) {
      const step = arrows.get(event.key)
      if (step) {
        event.preventDefault()
        const amount = event.shiftKey ? 1 : 16
        const point = { left: draft.box.left + step[0] * amount, top: draft.box.top + step[1] * amount }
        setDraft({ id, box: moveShortcut(boxes, id, area, point, true, reserved), keyboard: true })
      } else if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault()
        commit(id, draft.box)
      }
    }
  }

  return (
    <div className={styles.shortcuts} role="group" aria-label={strings.shortcuts} data-shortcut-layer="" data-overflow={overflow}>
      {apps.map(app => {
        const name = appName(app, language)
        const id = app.appId
        const box = boxes.get(id)!
        return (
          <button key={id} style={box} data-shortcut={id} data-moving={draft?.id === id}
            title={name} aria-label={withName(strings.openApp, name)}
            aria-keyshortcuts="M Shift+F10" aria-description={strings.shortcutKeys}
            onKeyDown={event => keys(event, app)}
            onBlur={() => { if (draft?.keyboard) cancel() }}
            onPointerDown={event => {
              if (event.button !== 0 || !event.isPrimary || event.ctrlKey) return
              cancel()
              suppressClick.current = false
              drag.current = { pointer: event.pointerId, x: event.clientX, y: event.clientY, start: box }
              event.currentTarget.setPointerCapture(event.pointerId)
            }}
            onPointerMove={event => pointer(event, id, false)}
            onPointerUp={event => pointer(event, id, true)}
            onPointerCancel={cancel}
            onLostPointerCapture={cancel}
            onContextMenu={event => {
              event.preventDefault()
              event.stopPropagation()
              cancel()
              setMenu({ app, origin: { x: event.clientX, y: event.clientY, target: event.currentTarget } })
            }}
            data-import=""
            ref={transfer.bind<HTMLButtonElement>((data, button) => {
              const text = asText(data)
              if (text === undefined || !app.fromText) return notice('incompatible')
              launch(app, button, app.fromText(text))
              notice()
            })}
            onClick={event => {
              if (event.detail && suppressClick.current) return
              launch(app, event.currentTarget)
            }}>
            <img src={app.icon} alt="" width="40" height="40" draggable={false} />
            <span>{name}</span>
          </button>
        )
      })}
      {draft?.keyboard && <div role="status" className={styles.hint}
        style={draft.box.top > area.height / 2 ? { top: 12 } : { bottom: 12 }}>
        <strong>{draft.box.left}, {draft.box.top}</strong> {strings.moveKeys}
      </div>}
      {menu && <ContextMenu origin={menu.origin} close={() => setMenu(undefined)} actions={[
        { label: withName(strings.openApp, appName(menu.app, language)),
          icon: <img alt="" src={menu.app.icon} width="18" height="18" />,
          run: () => launch(menu.app, menu.origin.target as HTMLButtonElement) },
        { label: strings.moveShortcut, shortcut: 'M', run: () => startKeyboard(menu.app.appId),
          icon: <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
            <path d="M12 2v20M2 12h20M9 5l3-3 3 3M5 9l-3 3 3 3M9 19l3 3 3-3M19 9l3 3-3 3" />
          </svg> },
        { label: strings.resetShortcuts, divider: true, disabled: !saved.length,
          run: () => updatePreferences({ shortcuts: [] }),
          icon: <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
            <path d="M3 4v6h6M3.3 10a9 9 0 1 1 1.1 7" />
          </svg> },
      ]} />}
    </div>
  )
}
