import { useContext, useState } from 'react'
import { Language } from '../../i18n'
import { FileIcon } from './Icon'
import { label, messages } from './messages'
import type { Entry } from './workspace'
import styles from './Window.module.css'

interface ListingProps {
  title: string
  folder: Entry
  entries: Entry[]
  selected: string[]
  active: boolean
  split: boolean
  filtered: boolean
  activate(): void
  choose(ids: string[]): void
  open(item: Entry): void
}

const columns = ['fileName', 'modified', 'type', 'size'] as const
type SortKey = typeof columns[number]

function compare(a: Entry, b: Entry, key: SortKey, language: string) {
  if (key === 'size') return (a.size ?? 0) - (b.size ?? 0)
  const field = key === 'fileName' ? 'name' : key === 'type' ? 'kind' : key
  return a[field].localeCompare(b[field], language, { numeric: true })
}

function size(item: Entry, language: string) {
  if (item.size === undefined) return '–'
  const unit = item.size >= 1048576 ? 2 : item.size >= 1024 ? 1 : 0
  const amount = (item.size / 1024 ** unit).toLocaleString(language, { maximumFractionDigits: 1 })
  return amount + ' ' + ['B', 'KiB', 'MiB'][unit]
}

export function Listing({ title, folder, entries, selected, active, split, filtered, activate, choose, open }: ListingProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const [sort, setSort] = useState<SortKey>('fileName')
  const [ascending, setAscending] = useState(true)
  const rows = [...entries].sort((a, b) =>
    Number(b.kind === 'folder') - Number(a.kind === 'folder') ||
    compare(a, b, sort, language) * (ascending ? 1 : -1))
  const date = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeZone: 'UTC' })

  return (
    <div role="group" aria-label={title} className={styles.pane} data-active={active}
      onFocus={activate} onPointerDown={activate}>
      {split && <button className={styles.paneLabel} onClick={activate}><FileIcon item={folder} />{folder.name}</button>}
      {folder.denied ? <p className={styles.message} role="alert">{strings.denied}</p> : (
        <div className={styles.list}>
          <div className={styles.columns}>
            {columns.map(column => (
              <button key={column} aria-label={label(strings.sort, strings[column])} onClick={() => {
                setAscending(sort !== column || !ascending)
                setSort(column)
              }}>
                {strings[column]}
                {sort === column && <span aria-hidden="true">{ascending ? '↑' : '↓'}</span>}
              </button>
            ))}
          </div>
          <div role="listbox" aria-label={folder.name}>
            {rows.map(item => (
              <button key={item.id} role="option" aria-selected={selected.includes(item.id)} aria-label={item.name}
                className={styles.row} title={item.name}
                onClick={() => choose([item.id])}
                onDoubleClick={() => open(item)}
                onKeyDown={event => {
                  if (event.key === 'Enter') {
                    event.preventDefault()
                    open(item)
                  }
                }}>
                <span><FileIcon item={item} /><span>{item.name}</span></span>
                <span>{date.format(new Date(item.modified))}</span>
                <span>{strings[item.kind]}</span>
                <span>{size(item, language)}</span>
              </button>
            ))}
          </div>
          {!rows.length && <p className={styles.message}>{filtered ? strings.noMatch : strings.empty}</p>}
        </div>
      )}
    </div>
  )
}
