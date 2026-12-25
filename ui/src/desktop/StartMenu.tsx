import { useContext, useId, useLayoutEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from 'react'
import mark from '../brand/runmybox-icon.svg'
import logo from '../brand/runmybox-on-dark.svg'
import { Language } from '../i18n'
import { Magnifier } from './AppSearch'
import { messages } from './messages'
import { appName, matchingApps, type RegisteredApp } from './registry'
import styles from './StartMenu.module.css'

interface StartMenuProps {
  apps: readonly RegisteredApp[]
  launch(app: RegisteredApp, button: HTMLButtonElement): void
}

export function StartMenu({ apps, launch }: StartMenuProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const root = useRef<HTMLDivElement>(null)
  const toggle = useRef<HTMLButtonElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const grid = useRef<HTMLDivElement>(null)
  const panelId = useId()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const matches = open ? matchingApps(apps, language, query) : []

  useLayoutEffect(() => {
    if (!open) return
    input.current?.focus()
    function dismiss(event: Event) {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    function escape(event: KeyboardEvent) {
      if (event.key !== 'Escape' || event.isComposing || event.defaultPrevented) return
      event.preventDefault()
      setOpen(false)
      toggle.current?.focus()
    }
    document.addEventListener('pointerdown', dismiss, true)
    document.addEventListener('focusin', dismiss)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', dismiss, true)
      document.removeEventListener('focusin', dismiss)
      document.removeEventListener('keydown', escape)
    }
  }, [open])

  function choose(app: RegisteredApp) {
    setOpen(false)
    launch(app, toggle.current!)
  }

  function browse(event: ReactKeyboardEvent, index?: number) {
    if (event.nativeEvent.isComposing || event.altKey || event.ctrlKey || event.metaKey) return
    const last = matches.length - 1
    if (last < 0) return
    let next: number
    if (index === undefined) {
      if (event.key === 'Enter') {
        event.preventDefault()
        choose(matches[0])
        return
      }
      if (event.key === 'ArrowDown') next = 0
      else if (event.key === 'ArrowUp') next = last
      else return
    } else {
      // The grid keeps two columns even at narrow widths. Return to search past either end.
      const lastRow = Math.floor(index / 2) === Math.floor(last / 2)
      switch (event.key) {
        case 'ArrowLeft': next = Math.max(0, index - 1); break
        case 'ArrowRight': next = Math.min(last, index + 1); break
        case 'ArrowUp': next = index - 2; break
        case 'ArrowDown': next = lastRow ? -1 : Math.min(last, index + 2); break
        case 'Home': next = 0; break
        case 'End': next = last; break
        default: return
      }
    }
    event.preventDefault()
    if (next < 0) input.current?.focus()
    else grid.current?.querySelectorAll('button')[next]?.focus()
  }

  return (
    <div ref={root} className={styles.start}>
      <button ref={toggle} type="button" className={styles.toggle}
        aria-label={strings.startMenu} title={strings.startMenu} aria-haspopup="dialog"
        aria-expanded={open} aria-controls={open ? panelId : undefined}
        onClick={() => { setQuery(''); setOpen(!open) }}>
        <picture>
          <source media="(max-width: 42rem)" srcSet={mark} />
          <img src={logo} alt="RunMyBox" height="22" draggable={false} />
        </picture>
        <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor"
          strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          <path d="M2 8l4-4 4 4" />
        </svg>
      </button>
      {open && (
        <div id={panelId} role="dialog" aria-label={strings.startMenu} className={styles.panel}
          data-rows={Math.min(4, Math.ceil(apps.length / 2))}>
          <label className={styles.field}>
            <Magnifier />
            <input ref={input} type="search" aria-label={strings.search} placeholder={strings.search}
              autoComplete="off" spellCheck={false} value={query} aria-controls={`${panelId}-apps`}
              onChange={event => setQuery(event.target.value)} onKeyDown={event => browse(event)} />
            <kbd aria-hidden="true">Esc</kbd>
          </label>
          <div className={styles.heading}>
            {query ? (
              <button type="button" onClick={() => { setQuery(''); input.current?.focus() }}>
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
                  strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="M14 8H2m5-5L2 8l5 5" />
                </svg>
                {strings.allApps}
              </button>
            ) : strings.allApps}
          </div>
          <div id={`${panelId}-apps`} ref={grid} role="group" aria-label={strings.apps} className={styles.apps}>
            {matches.map((app, index) => (
              <button key={app.appId} type="button" onKeyDown={event => browse(event, index)}
                onClick={() => choose(app)}>
                <img src={app.icon} alt="" width="40" height="40" draggable={false} />
                {appName(app, language)}
              </button>
            ))}
            {!matches.length && <p role="status">{strings.noResults}</p>}
          </div>
        </div>
      )}
    </div>
  )
}
