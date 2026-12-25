import { useCallback, useContext, useId, useLayoutEffect, useRef } from 'react'
import { Language } from '../i18n'
import { messages, withName } from './messages'
import { noticeText, type useNotifications } from './notifications'
import styles from './NotificationCenter.module.css'

export type NotificationCenterProps = ReturnType<typeof useNotifications>['center']

function Bell({ size = 20 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M5.5 9a6.5 6.5 0 0 1 13 0c0 3.5.7 5.2 1.8 6.8a1 1 0 0 1-.8 1.6h-15a1 1 0 0 1-.8-1.6C4.8 14.2 5.5 12.5 5.5 9ZM9.7 20.1a2.7 2.7 0 0 0 4.6 0" />
    </svg>
  )
}

const icons = {
  fileUpload: 'M12 16V3m-5 5 5-5 5 5M4 14v5a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5',
  openSelection: 'M13 3H6a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9l-6-6Zm0 0v6h6M9 13h6m-6 4h4',
  health: 'M2 12h5l3-8 4 16 3-8h5',
  desktopLayout: 'M3 5h18v14H3zM3 10h18M10 10v9',
}

export function NotificationCenter({ open, setOpen, entries, dismiss }: NotificationCenterProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const root = useRef<HTMLDivElement>(null)
  const toggle = useRef<HTMLButtonElement>(null)
  const close = useRef<HTMLButtonElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const id = useId()
  const unread = entries.filter(entry => entry.unread).length
  const label = unread ? strings.notificationsUnread.replace('{count}', String(unread)) : strings.notifications

  const finish = useCallback(() => {
    setOpen(false)
    toggle.current?.focus()
  }, [setOpen])

  useLayoutEffect(() => {
    if (!open) return
    close.current?.focus()
    function outside(event: Event) {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    function escape(event: KeyboardEvent) {
      if (event.key === 'Escape' && !event.defaultPrevented) {
        event.preventDefault()
        finish()
      }
    }
    document.addEventListener('pointerdown', outside, true)
    document.addEventListener('focusin', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside, true)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open, setOpen, finish])

  return (
    <div ref={root}>
      <button ref={toggle} type="button" className={styles.toggle} aria-label={label} title={label}
        aria-haspopup="dialog" aria-expanded={open} aria-controls={open ? id : undefined}
        onClick={() => open ? finish() : setOpen(true)}>
        <Bell />
        {unread > 0 && <span aria-hidden="true">{unread}</span>}
      </button>
      {open && (
        <div id={id} role="dialog" aria-labelledby={`${id}-title`} className={styles.panel}>
          <header>
            <h2 id={`${id}-title`}>{strings.notifications}</h2>
            <button type="button" ref={close} aria-label={strings.closeNotifications} title={strings.closeNotifications}
              onClick={finish}>
              <svg width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor"
                strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="m4 7 5 5 5-5" />
              </svg>
            </button>
          </header>
          {entries.length === 0
            ? <div className={styles.empty} role="status"><Bell size={30} />{strings.noNotifications}</div>
            : <ul ref={list} aria-live="polite">
              {entries.map(({ kind, time }, index) => {
                const { subject, body, icon } = noticeText(language, kind)
                const remove = withName(strings.dismissNotification, subject)
                return (
                  <li key={typeof kind === 'string' ? kind : kind.resource}>
                    <svg className={styles.icon} width="18" height="18" viewBox="0 0 24 24" fill="none"
                      stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d={icons[icon]} />
                    </svg>
                    <div>
                      <div className={styles.subject}>
                        <strong>{subject}</strong>
                        <time dateTime={time.toISOString()} title={time.toLocaleString(language)}>
                          {time.toLocaleTimeString(language, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })}
                        </time>
                      </div>
                      <p>{body}</p>
                    </div>
                    <button type="button" title={remove} aria-label={remove} onClick={() => {
                      const buttons = list.current!.querySelectorAll('button')
                      const next = buttons[index + 1] ?? buttons[index - 1] ?? close.current
                      dismiss(kind)
                      next?.focus()
                    }}>
                      <svg width="16" height="16" viewBox="0 0 16 16" stroke="currentColor"
                        strokeWidth="1.5" strokeLinecap="round" aria-hidden="true">
                        <path d="m4 4 8 8m0-8-8 8" />
                      </svg>
                    </button>
                  </li>
                )
              })}
            </ul>}
        </div>
      )}
    </div>
  )
}
