import { useContext, useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { Language } from '../i18n'
import { messages } from './messages'
import { appName, type RegisteredApp } from './registry'
import styles from './AppSearch.module.css'

interface SearchProps {
  apps: readonly RegisteredApp[]
  launch(app: RegisteredApp, button: HTMLButtonElement): void
}

function Magnifier() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="1.9" strokeLinecap="round" aria-hidden="true">
      <circle cx="10.5" cy="10.5" r="7.5" />
      <path d="m16 16 5 5" />
    </svg>
  )
}

export function AppSearch({ apps, launch }: SearchProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const root = useRef<HTMLDivElement>(null)
  const toggle = useRef<HTMLButtonElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const returnTo = useRef<HTMLElement | null>(null)
  const listId = useId()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [index, setIndex] = useState(0)
  const term = query.trim().toLocaleLowerCase(language)
  const matches = apps.filter(app => [appName(app, language), app.englishName]
    .some(name => name.toLocaleLowerCase(language).includes(term)))
  const selected = matches[index]

  function show(origin: HTMLElement | null) {
    returnTo.current = origin
    setQuery('')
    setIndex(0)
    setOpen(true)
  }

  function choose(app: RegisteredApp) {
    setOpen(false)
    launch(app, toggle.current!)
  }

  useEffect(() => {
    function shortcut(event: KeyboardEvent) {
      if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey
          || event.isComposing || event.defaultPrevented || open) return
      const origin = document.activeElement as HTMLElement | null
      if (origin?.closest('input, textarea, select, [contenteditable]')) return
      event.preventDefault()
      show(origin === document.body ? toggle.current : origin)
    }
    function dismiss(event: Event) {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('keydown', shortcut)
    if (open) {
      document.addEventListener('pointerdown', dismiss)
      document.addEventListener('focusin', dismiss)
    }
    return () => {
      document.removeEventListener('keydown', shortcut)
      document.removeEventListener('pointerdown', dismiss)
      document.removeEventListener('focusin', dismiss)
    }
  }, [open])

  useLayoutEffect(() => {
    if (open) input.current?.focus()
  }, [open])

  useLayoutEffect(() => {
    if (open) document.getElementById(`${listId}-${index}`)?.scrollIntoView({ block: 'nearest' })
  }, [open, listId, index, query])

  return (
    <div ref={root}>
      <button ref={toggle} aria-label={strings.search} title={`${strings.search} (/)`}
        aria-expanded={open} aria-keyshortcuts="/" className={styles.toggle}
        onClick={() => open ? setOpen(false) : show(toggle.current)}>
        <Magnifier />
      </button>
      {open && (
        <div className={styles.panel}>
          <label className={styles.field}>
            <Magnifier />
            <input ref={input} type="search" role="combobox" value={query} autoComplete="off"
              aria-label={strings.search} placeholder={strings.search} aria-expanded="true"
              aria-controls={listId} aria-autocomplete="list"
              aria-activedescendant={selected ? `${listId}-${index}` : undefined}
              onChange={event => { setQuery(event.target.value); setIndex(0) }}
              onKeyDown={event => {
                if (event.nativeEvent.isComposing) return
                if (event.key === 'Escape') {
                  event.preventDefault()
                  setOpen(false)
                  const target = returnTo.current?.isConnected ? returnTo.current : toggle.current
                  target?.focus()
                } else if (event.key === 'Enter' && selected) {
                  event.preventDefault()
                  choose(selected)
                } else if (matches.length && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
                  event.preventDefault()
                  const step = event.key === 'ArrowDown' ? 1 : -1
                  setIndex((index + step + matches.length) % matches.length)
                }
              }} />
            <kbd>Esc</kbd>
          </label>
          <ul id={listId} role="listbox" aria-label={strings.apps}>
            {matches.map((app, i) => (
              <li key={app.appId} id={`${listId}-${i}`} role="option" aria-selected={app === selected}
                onPointerMove={() => setIndex(i)} onClick={() => choose(app)}>
                <img src={app.icon} alt="" width="32" height="32" />
                {appName(app, language)}
                {app === selected && <span aria-hidden="true">↵</span>}
              </li>
            ))}
          </ul>
          {!matches.length && <p role="status">{strings.noResults}</p>}
        </div>
      )}
    </div>
  )
}
