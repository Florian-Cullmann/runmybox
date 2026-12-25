import {
  Component, memo, Suspense, useContext, useLayoutEffect, useMemo, useRef, useState,
  type Dispatch, type ReactNode,
} from 'react'
import { Language } from '../i18n'
import { edges, type Size } from './bounds'
import { usePlacement } from './usePlacement'
import type { MenuAction, WindowServices } from './app'
import { ErrorNotice } from './ErrorNotice'
import { messages, withName } from './messages'
import { windowLabel, type WindowEvent, type WindowInstance } from './windows'
import styles from './WindowFrame.module.css'

class WindowErrorBoundary extends Component<{ children: ReactNode }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (this.state.failed) {
      return <ErrorNotice kind="appFailed" />
    }
    return this.props.children
  }
}

interface FrameProps {
  instance: WindowInstance
  focused: boolean
  area: Size
  layer: number
  showApps?(): void
  dispatch: Dispatch<WindowEvent>
}

// Unmount the app immediately. Only an empty, non-interactive outline fades out.
function showCloseOutline(frame: HTMLElement) {
  if (frame.hidden || frame.hasAttribute('data-phone') || !frame.isConnected) return
  const outline = document.createElement('div')
  outline.className = styles.outline
  outline.inert = true
  outline.style.cssText = frame.style.cssText
  frame.after(outline)
  const fade = outline.getAnimations?.()[0]
  const remove = () => outline.remove()
  if (fade) fade.finished.then(remove, remove)
  else remove()
}

export const WindowFrame = memo(function WindowFrame({ instance, focused, layer, area, showApps, dispatch }: FrameProps) {
  const { id, app, initialState } = instance
  const phone = !!showApps
  const placement = usePlacement(area, instance.normal, instance.mode,
    (mode, normal) => dispatch({ type: 'place', id, mode, normal }))
  const language = useContext(Language)
  const strings = messages.get(language)
  const [actions, setMenu] = useState<readonly MenuAction[]>([])
  const frame = useRef<HTMLElement>(null)
  const allowClose = useRef<() => boolean>(undefined)
  const lastControl = useRef<HTMLElement>(null)
  const label = windowLabel(instance, language)

  const services = useMemo<WindowServices>(() => ({
    setTitle: title => dispatch({ type: 'title', id, title }),
    setMenu,
    requestFocus: () => dispatch({ type: 'focus', id }),
    requestClose() {
      if (allowClose.current?.() === false) return
      if (frame.current) showCloseOutline(frame.current)
      dispatch({ type: 'close', id })
    },
    onBeforeClose(allow) {
      allowClose.current = allow
      return () => {
        if (allowClose.current === allow) allowClose.current = undefined
      }
    },
    publishState: snapshot => dispatch({ type: 'publish', id, snapshot }),
  }), [dispatch, id])

  useLayoutEffect(() => {
    if (focused && !frame.current?.contains(document.activeElement)) {
      lastControl.current?.focus()
      if (!frame.current?.contains(document.activeElement)) frame.current?.focus()
    }
  }, [focused, instance.activation])

  return (
    <>
      {!phone && placement.hint && <div className={styles.hint} style={{ ...placement.hint, zIndex: layer }} />}
      <section
        ref={frame}
        style={phone ? undefined : { ...placement.box, zIndex: layer }}
        hidden={phone ? !focused : !layer}
        inert={phone ? !focused : !layer}
        data-mode={phone ? undefined : instance.mode}
        data-phone={phone || undefined}
        {...(!phone && placement.handlers)}
        className={styles.frame}
        aria-label={label}
        data-focused={focused}
        tabIndex={-1}
        onPointerDown={services.requestFocus}
        onFocus={event => {
          if (!event.currentTarget.contains(event.target)) return
          if (event.target !== event.currentTarget && !event.target.closest('header')) lastControl.current = event.target
          services.requestFocus()
        }}
      >
        <header className={styles.bar} onPointerDown={event => { if (!phone) placement.begin(event) }}
          onDoubleClick={event => {
            if (!phone && !(event.target as Element).closest('button, label')) placement.toggle()
          }}>
          {showApps && <button className={styles.apps} onClick={showApps}>
            <svg width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden="true">
              <rect x="2" y="2" width="6" height="6" rx="1.5" /><rect x="12" y="2" width="6" height="6" rx="1.5" />
              <rect x="2" y="12" width="6" height="6" rx="1.5" /><rect x="12" y="12" width="6" height="6" rx="1.5" />
            </svg>
            {strings.apps}
          </button>}
          <img src={app.icon} alt="" width="20" height="20" draggable={false} />
          <h2>{label}</h2>
          {actions.length > 0 && (
            <label className={styles.menu}>
              <span aria-hidden="true">•••</span>
              <select
                aria-label={withName(strings.actionsFor, label)}
                value=""
                onChange={event => {
                  const action = actions.find(item => item.id === event.target.value)
                  if (action && !action.disabled) action.run()
                }}
              >
                <option value="" disabled>{strings.actions}</option>
                {actions.map(action => (
                  <option key={action.id} value={action.id} disabled={action.disabled}>
                    {action.label}
                  </option>
                ))}
              </select>
            </label>
          )}
          {!phone && <button aria-label={withName(strings.minimize, label)} onClick={() => dispatch({ type: 'minimize', id })}>
            <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
              <path d="M2 8h12" stroke="currentColor" strokeWidth="1.4" />
            </svg>
          </button>}
          {!phone && <button aria-label={withName(placement.normal ? strings.maximize : strings.restore, label)} onClick={placement.toggle}>
            <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.3">
              {placement.normal ? <rect x="3" y="3" width="10" height="10" rx="0.5" /> :
                <path d="M5 5V2h9v9h-3M2 5h9v9H2Z" />}
            </svg>
          </button>}
          <button className={styles.close} aria-label={withName(strings.closeWindow, label)} onClick={services.requestClose}>
            <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
              <path d="M3 3l10 10M13 3 3 13" fill="none" stroke="currentColor" strokeWidth="1.5" />
            </svg>
          </button>
        </header>
        <WindowErrorBoundary>
          <Suspense fallback={<p role="status">{strings.opening}</p>}>
            <app.Window windowId={id} focused={focused} services={services} initialState={initialState} />
          </Suspense>
        </WindowErrorBoundary>
        {!phone && placement.normal && edges.map(edge => (
          <div key={edge} aria-hidden="true" data-resize={edge}
            onPointerDown={event => placement.begin(event, edge)} />
        ))}
      </section>
    </>
  )
})
