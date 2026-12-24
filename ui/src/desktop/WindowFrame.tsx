import {
  Component, memo, Suspense, useContext, useLayoutEffect, useMemo, useRef, useState,
  type Dispatch, type ReactNode,
} from 'react'
import { Language } from '../i18n'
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
  dispatch: Dispatch<WindowEvent>
}

export const WindowFrame = memo(function WindowFrame({ instance, focused, dispatch }: FrameProps) {
  const { id, app, initialState } = instance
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
      frame.current?.scrollIntoView({ block: 'nearest' })
    }
  }, [focused, instance.activation])

  return (
    <section
      ref={frame}
      className={styles.frame}
      aria-label={label}
      data-focused={focused}
      tabIndex={-1}
      onPointerDown={services.requestFocus}
      onFocus={event => {
        if (event.target !== event.currentTarget) lastControl.current = event.target
        services.requestFocus()
      }}
    >
      <header className={styles.bar}>
        <img src={app.icon} alt="" width="22" height="22" />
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
    </section>
  )
})
