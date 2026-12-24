import { useContext, useState } from 'react'
import { Language } from '../../i18n'
import { FileIcon, Icon } from './Icon'
import { label, messages } from './messages'
import type { Catalog, Entry } from './workspace'
import styles from './Window.module.css'

interface SidebarProps {
  catalog: Catalog
  current: string
  go(folder: string): void
}

export function Sidebar({ catalog, current, go }: SidebarProps) {
  const strings = messages.get(useContext(Language))
  const [collapsed, setCollapsed] = useState<string[]>([])

  function link(item: Entry) {
    return (
      <button key={item.id} aria-current={current === item.id ? 'location' : undefined}
        onClick={() => go(item.id)} title={item.name}>
        <FileIcon item={item} /><span>{item.name}</span>
      </button>
    )
  }

  function branch(item: Entry, depth: number) {
    const children = catalog.children(item.id).filter(child => child.kind === 'folder')
    const expanded = !collapsed.includes(item.id)
    return (
      <li key={item.id}>
        <div className={styles.branch} style={{ paddingLeft: depth * 14 }}>
          {children.length ? (
            <button aria-expanded={expanded} aria-label={label(expanded ? strings.collapse : strings.expand, item.name)}
              onClick={() => setCollapsed(expanded ? [...collapsed, item.id] : collapsed.filter(id => id !== item.id))}>
              <Icon name="chevron" size={14} />
            </button>
          ) : <span />}
          {link(item)}
        </div>
        {expanded && children.length > 0 && <ul>{children.map(child => branch(child, depth + 1))}</ul>}
      </li>
    )
  }

  return (
    <nav className={styles.sidebar} aria-label={strings.folders}>
      {catalog.has('docs') && <>
        <h3>{strings.favorites}</h3>
        {['docs', 'photos'].map(id => link(catalog.get(id)))}
      </>}
      <h3>{strings.places}</h3>
      <ul>{catalog.children().map(root => branch(root, 0))}</ul>
    </nav>
  )
}
