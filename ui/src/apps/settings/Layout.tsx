import { useContext, useRef, useState, type ComponentType, type ReactNode } from 'react'
import { Language } from '../../i18n'
import { SessionUser } from '../../desktop/SessionToken'
import { messages } from './messages'
import styles from './Layout.module.css'

export interface SettingsModule {
  title(language: string): string
  keywords?(language: string): string
  icon: string
  Panel: ComponentType<Navigation>
}

export interface Navigation {
  modules: Record<string, SettingsModule>
  active: string
  select(path: string): void
}

export interface Destination {
  title(language: string): string
  icon: string
  keywords?(language: string): string
  open(): void
  current: boolean
}

interface LayoutProps extends Navigation {
  links: Destination[]
  overview(): void
  locked: boolean
  children: ReactNode
}

export function Glyph({ path }: { path: string }) {
  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"
    strokeLinecap="round" strokeLinejoin="round" width="18" height="18" aria-hidden="true">
    <path d={path} />
  </svg>
}

export function Layout({ modules, active, select, links, overview, locked, children }: LayoutProps) {
  const language = useContext(Language)
  const t = messages.get(language)
  const user = useContext(SessionUser)
  const [query, setQuery] = useState('')
  const [expanded, setExpanded] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const firstResult = useRef<HTMLButtonElement>(null)
  const content = useRef<HTMLDivElement>(null)
  const terms = query.toLowerCase().trim().split(/\s+/)
  const searching = Boolean(terms[0])
  const entries = Object.entries(modules).flatMap(([path, module]) => {
    const selected = path === active
    const category: Destination = {
      title: module.title, icon: module.icon, keywords: module.keywords,
      current: selected && !links.some(item => item.current),
      open: selected ? overview : () => select(path),
    }
    const subpages = selected ? links.map(item => ({ item, nested: true, key: path + '/' + item.title('en') })) : []
    return [{ item: category, nested: false, key: path }, ...subpages]
  })
  const results = entries.filter(({ item }) => {
    const text = [language, 'en'].map(lang => item.title(lang) + ' ' + (item.keywords?.(lang) ?? '')).join(' ').toLowerCase()
    return terms.every(term => text.includes(term))
  })

  function reset() {
    setQuery('')
    setExpanded(false)
  }

  function go(item: Destination) {
    if (locked) return
    reset()
    item.open()
    content.current?.focus()
  }

  return (
    <div className={styles.app}>
      <div className={styles.layout}>
        <aside className={styles.sidebar} onKeyDown={event => {
          if (event.key === 'Escape') {
            reset()
            input.current?.focus()
          }
        }}>
          {user && <div className={styles.identity}>
            <span aria-hidden="true">{user[0].toUpperCase()}</span>
            <div><strong>{user}</strong><small>{t.account}</small></div>
          </div>}
          <div className={styles.toolbar}>
            <button type="button" className={styles.toggle} aria-label={t.navigation}
              aria-expanded={expanded || searching} disabled={locked}
              onClick={() => { setExpanded(!expanded && !searching); setQuery('') }}>
              <Glyph path="M3 5h18M3 12h18M3 19h18" />
            </button>
            <div className={styles.search}>
              <Glyph path="M16 16l5 5M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0" />
              <input ref={input} type="search" aria-label={t.search} placeholder={t.search} value={query} disabled={locked}
                onChange={event => setQuery(event.target.value)}
                onKeyDown={event => {
                  if (event.nativeEvent.isComposing) return
                  if (event.key === 'Enter' && searching && results[0]) go(results[0].item)
                  if (event.key === 'ArrowDown') {
                    event.preventDefault()
                    setExpanded(true)
                    requestAnimationFrame(() => firstResult.current?.focus())
                  }
                }} />
              {query && <button disabled={locked} aria-label={t.clear} onClick={() => { reset(); input.current?.focus() }}>
                <Glyph path="m6 6 12 12M6 18 18 6" />
              </button>}
            </div>
          </div>
          <nav aria-label={t.navigation} data-expanded={expanded || searching} onKeyDown={event => {
            if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return
            event.preventDefault()
            const button = event.target as HTMLButtonElement
            const next = event.key === 'ArrowUp' ? button.previousElementSibling : button.nextElementSibling
            if (next instanceof HTMLButtonElement) next.focus()
            else input.current?.focus()
          }}>
            {results.map(({ item, nested, key }, index) =>
              <button key={key} ref={index === 0 ? firstResult : undefined}
                disabled={locked} data-child={nested && !searching}
                aria-current={item.current ? 'page' : undefined}
                onClick={() => go(item)}>
                <Glyph path={item.icon} />{item.title(language)}
              </button>,
            )}
            {!results.length && <p role="status">{t.noResults}</p>}
          </nav>
        </aside>
        <div ref={content} tabIndex={-1} className={styles.content} onClick={reset}>{children}</div>
      </div>
    </div>
  )
}
