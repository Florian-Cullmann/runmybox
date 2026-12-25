import { useContext, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Language } from '../i18n'
import { messages, withName } from './messages'
import { useDesktopPreferences } from './preferences'
import { appName, type RegisteredApp } from './registry'
import { windowLabel, type WindowInstance } from './windows'
import bar from './Taskbar.module.css'
import styles from './TaskList.module.css'

export interface TaskListProps {
  apps: readonly RegisteredApp[]
  windows: WindowInstance[]
  focusedId?: string
  launch(app: RegisteredApp, button: HTMLButtonElement): void
  activate(id: string): void
}

interface Editor {
  origin: HTMLButtonElement
  app?: RegisteredApp
  action?: HTMLButtonElement
}

function Pin() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="m13 3 8 8m-7-7-5 5-5 1 10 10 1-5 5-5M9 15l-6 6" />
    </svg>
  )
}

export function TaskList({ apps, windows, focusedId, launch, activate }: TaskListProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const { preferences, updatePreferences } = useDesktopPreferences()
  const pins = preferences.pins ?? apps.map(app => app.appId)
  // Keep unavailable IDs in the account layout. Only registered apps get controls.
  const available = new Map(apps.map(app => [app.appId, app]))
  const pinned = pins.flatMap(id => {
    const app = available.get(id)
    available.delete(id)
    return app ? [app] : []
  })
  const ordered = [...pinned, ...available.values()]
  const tasks = useRef<HTMLDivElement>(null)
  const controls = useRef<HTMLDivElement>(null)
  const toggle = useRef<HTMLButtonElement>(null)
  const panel = useRef<HTMLDivElement>(null)
  const [editor, setEditor] = useState<Editor>()

  useLayoutEffect(() => {
    const list = tasks.current!
    function reveal() {
      const current = list.querySelector(':focus') ?? list.querySelector('[aria-current="true"]')
      current?.scrollIntoView({ inline: 'nearest', block: 'nearest' })
    }
    reveal()
    const observer = new ResizeObserver(reveal)
    observer.observe(list)
    return () => observer.disconnect()
  }, [focusedId, preferences.pins])

  useLayoutEffect(() => {
    if (!editor) return
    const row = editor.app && panel.current?.querySelector(`[data-app="${editor.app.appId}"]`)
    const action = editor.action
    if (action?.isConnected && !action.disabled) action.focus()
    else (row ?? panel.current)?.querySelector('button')?.focus()
  }, [editor])

  const open = !!editor
  useEffect(() => {
    if (!open) return
    function dismiss(event: Event) {
      if (!controls.current?.contains(event.target as Node)) setEditor(undefined)
    }
    document.addEventListener('pointerdown', dismiss)
    document.addEventListener('focusin', dismiss)
    return () => {
      document.removeEventListener('pointerdown', dismiss)
      document.removeEventListener('focusin', dismiss)
    }
  }, [open])

  function change(app: RegisteredApp, direction = 0, action?: HTMLButtonElement) {
    if (!editor) return
    const id = app.appId
    const index = pins.indexOf(id)
    const next = [...pins]
    if (direction) {
      const neighbor = pinned[pinned.indexOf(app) + direction]
      if (!neighbor) return
      const other = pins.indexOf(neighbor.appId)
      next[index] = neighbor.appId
      next[other] = id
    } else if (index === -1) next.push(id)
    else next.splice(index, 1)
    updatePreferences({ pins: next })
    // Moving a row can drop focus or disable the arrow used to reach an end.
    setEditor({ ...editor, app, action })
  }

  return (
    <>
      <div ref={tasks} className={bar.tasks} onWheel={event => {
        if (!event.deltaX && !event.ctrlKey && !event.shiftKey) event.currentTarget.scrollLeft += event.deltaY
      }}>
        {ordered.flatMap((app, index) => {
          const running = windows.filter(win => win.app.appId === app.appId)
          const isPinned = index < pinned.length
          if (!isPinned && !running.length) return []
          const status = isPinned ? strings.pinned : strings.unpinned
          return (running.length ? running : [undefined]).map((win, i) => {
            const label = win ? withName(strings.switchTo, windowLabel(win, language)) : appName(app, language)
            return (
              <button key={i === 0 ? app.appId : `window:${win!.id}`} className={bar.task} data-pinned={isPinned}
                title={`${label} · ${status}`} aria-label={label} aria-description={status} aria-current={win && win.id === focusedId}
                aria-keyshortcuts="Shift+F10"
                onContextMenu={event => {
                  event.preventDefault()
                  setEditor({ origin: event.currentTarget, app })
                }}
                onKeyDown={event => {
                  if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
                    event.preventDefault()
                    setEditor({ origin: event.currentTarget, app })
                  }
                }}
                onClick={event => win ? activate(win.id) : launch(app, event.currentTarget)}>
                <img src={app.icon} alt="" width="26" height="26" draggable={false} />
                {running.length > 1 && <span>{win?.number}</span>}
              </button>
            )
          })
        })}
      </div>
      <div ref={controls} className={styles.controls}>
        <button ref={toggle} className={styles.toggle} aria-label={strings.taskbarApps} title={strings.taskbarApps}
          aria-expanded={open} aria-haspopup="dialog"
          onClick={event => setEditor(open ? undefined : { origin: event.currentTarget })}>
          <Pin />
        </button>
        {editor && (
          <div ref={panel} className={styles.panel} role="dialog" aria-label={strings.taskbarApps}
            onKeyDown={event => {
              if (event.key !== 'Escape') return
              event.preventDefault()
              setEditor(undefined)
              const origin = editor.origin
              if (origin.isConnected) origin.focus()
              else toggle.current?.focus()
            }}>
            <h2>{strings.taskbarApps}</h2>
            {ordered.map((app, index) => {
              const isPinned = index < pinned.length
              const name = appName(app, language)
              const label = withName(isPinned ? strings.unpinApp : strings.pinApp, name)
              return (
                <div key={app.appId} className={styles.row} data-app={app.appId} data-pinned={isPinned}
                  onKeyDown={event => {
                    if (event.altKey || event.ctrlKey || event.metaKey) return
                    if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
                      event.preventDefault()
                      const step = event.key === 'ArrowUp' ? -1 : 1
                      const next = ordered[(index + step + ordered.length) % ordered.length]
                      setEditor({ origin: editor.origin, app: next })
                    } else if (isPinned && (event.key === 'ArrowLeft' || event.key === 'ArrowRight')) {
                      event.preventDefault()
                      change(app, event.key === 'ArrowLeft' ? -1 : 1)
                    }
                  }}>
                  <button className={styles.pin} aria-label={label} title={label}
                    aria-keyshortcuts={isPinned ? 'ArrowLeft ArrowRight' : undefined}
                    onClick={() => change(app)}>
                    <img src={app.icon} alt="" width="24" height="24" />
                    {name}
                    <Pin />
                  </button>
                  {isPinned && [-1, 1].map(step => {
                    const move = withName(step < 0 ? strings.moveLeft : strings.moveRight, name)
                    return (
                      <button key={step} disabled={!pinned[index + step]} aria-label={move} title={move}
                        onClick={event => change(app, step, event.currentTarget)}>
                        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
                          strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                          <path d={step < 0 ? 'M10 3 5 8l5 5' : 'm6 3 5 5-5 5'} />
                        </svg>
                      </button>
                    )
                  })}
                </div>
              )
            })}
          </div>
        )}
      </div>
    </>
  )
}
