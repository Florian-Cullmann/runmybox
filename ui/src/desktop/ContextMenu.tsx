import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import styles from './ContextMenu.module.css'

export interface MenuOrigin {
  x: number
  y: number
  target: HTMLElement
}

export interface Command {
  label: string
  icon?: ReactNode
  shortcut?: string
  disabled?: boolean
  divider?: boolean
  run(): void
}

export function ContextMenu({ origin, actions, close }: {
  origin: MenuOrigin
  actions: Command[]
  close(): void
}) {
  const ref = useRef<HTMLDivElement>(null)
  const dismiss = useRef(close)
  dismiss.current = close

  useLayoutEffect(() => {
    const menu = ref.current!
    function position() {
      menu.style.left = Math.max(4, Math.min(origin.x, innerWidth - menu.offsetWidth - 4)) + 'px'
      menu.style.top = Math.max(4, Math.min(origin.y, innerHeight - menu.offsetHeight - 4)) + 'px'
    }
    function outside(event: Event) {
      if (!menu.contains(event.target as Node)) dismiss.current()
    }
    position()
    menu.querySelector<HTMLButtonElement>('button:not([disabled])')?.focus({ preventScroll: true })
    window.addEventListener('resize', position)
    document.addEventListener('pointerdown', outside, true)
    document.addEventListener('focusin', outside)
    return () => {
      window.removeEventListener('resize', position)
      document.removeEventListener('pointerdown', outside, true)
      document.removeEventListener('focusin', outside)
    }
  }, [origin])

  function finish() {
    close()
    origin.target.focus({ preventScroll: true })
  }

  return createPortal(
    <div role="menu" className={styles.menu} ref={ref}
      onContextMenu={event => event.preventDefault()}
      onKeyDown={event => {
        event.stopPropagation()
        if (event.key === 'Escape' || event.key === 'Tab') {
          event.preventDefault()
          finish()
        } else if (['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) {
          event.preventDefault()
          const buttons = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button:not([disabled])'))
          const step = event.key === 'ArrowDown' ? 1 : -1
          const next = (buttons.indexOf(document.activeElement as HTMLButtonElement) + step + buttons.length) % buttons.length
          buttons[event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1 : next]?.focus()
        }
      }}>
      {actions.map(action => (
        <button key={action.label} role="menuitem" disabled={action.disabled} data-divider={action.divider}
          onClick={() => { finish(); action.run() }}>
          {action.icon}{action.label}
          {action.shortcut && <kbd aria-hidden="true">{action.shortcut}</kbd>}
        </button>
      ))}
    </div>,
    document.body,
  )
}
