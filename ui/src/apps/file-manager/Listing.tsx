import { useContext, useRef, useState, type KeyboardEvent } from 'react'
import { ContextMenu, type MenuOrigin } from '../../desktop/ContextMenu'
import { PhoneView } from '../../desktop/phone/view'
import { createPortal } from 'react-dom'
import { useDrag, type Transfer, type useTransfer } from '../../desktop/transfer'
import { command, selection } from './commands'
import { canPick, canReceive, dropMode, payload } from './transfer'
import { Language } from '../../i18n'
import { FileIcon, Icon } from './Icon'
import { searchMessages } from './search/ContentSearch'
import { label, messages } from './messages'
import type { Entry } from './workspace'
import { Uploads, type UploadControls } from './Uploads'
import styles from './Window.module.css'

interface ListingProps {
  title: string
  folder: Entry
  entries: Entry[]
  selected: string[]
  active: boolean
  split: boolean
  filtered: boolean
  searchMessage?: 'prompt' | 'searching' | 'failed'
  server?: { token: string, rename(item: Entry): void, refresh(): void }
  bridge: ReturnType<typeof useTransfer>
  copy(items: Entry[], mode: Transfer['mode']): void
  paste(destination: string, selection?: Transfer): void
  pasteLabel: string
  transferring: boolean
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

export function Listing({ title, folder, entries, selected, active, split, filtered, searchMessage, activate, choose, open, bridge,
                          copy, paste, pasteLabel, transferring, server }: ListingProps) {
  const language = useContext(Language)
  const phone = useContext(PhoneView)
  const strings = messages.get(language)
  const [menu, setMenu] = useState<MenuOrigin & { item?: Entry }>()
  const drag = useDrag(bridge, dropMode)
  const uploads = useRef<UploadControls>(null)
  const uploadLocation = server && canReceive(folder, true) ? folder.server : undefined
  const anchor = useRef<string>(undefined)
  const [sort, setSort] = useState<SortKey>('fileName')
  const [ascending, setAscending] = useState(true)
  const rows = [...entries].sort((a, b) =>
    Number(b.kind === 'folder') - Number(a.kind === 'folder') ||
    compare(a, b, sort, language) * (ascending ? 1 : -1))
  const date = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeZone: 'UTC' })

  const picked = rows.filter(row => selected.includes(row.id))
  const all = () => choose(rows.map(item => item.id))
  function context(origin: MenuOrigin, item?: Entry) {
    activate()
    if (item && !selected.includes(item.id)) choose([item.id])
    setMenu({ ...origin, item })
  }

  function keys(event: KeyboardEvent<HTMLDivElement>) {
    if (event.defaultPrevented) return
    if (server && event.key === 'F2' && picked.length === 1 && picked[0].server?.canRename) {
      event.preventDefault()
      server.rename(picked[0])
      return
    }
    if (folder.denied || folder.problem) return
    const action = command(event)
    if (action) {
      event.preventDefault()
      if (action === 'a') all()
      else if (action === 'v') {
        if (!server || canReceive(folder, true)) paste(folder.id)
      }
      else copy(picked, action === 'x' ? 'move' : 'copy')
      return
    }
    const target = event.target as HTMLElement
    if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
      event.preventDefault()
      const box = target.getBoundingClientRect()
      context({ target, x: box.left + 18, y: box.bottom }, rows.find(row => row.id === target.dataset.entry))
    }
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      const i = rows.findIndex(item => item.id === target.dataset.entry)
      const next = Math.max(0, Math.min(rows.length - 1, i + (event.key === 'ArrowDown' ? 1 : -1)))
      if (!rows[next]) return
      event.currentTarget.querySelectorAll<HTMLButtonElement>('[role=option]')[next]?.focus()
      if (event.shiftKey && i >= 0) {
        const start = rows.findIndex(item => item.id === anchor.current)
        const from = start < 0 ? i : start
        choose(rows.slice(Math.min(next, from), Math.max(next, from) + 1).map(item => item.id))
      } else {
        anchor.current = rows[next].id
        choose([rows[next].id])
      }
    }
  }

  return (
    <div role="group" aria-label={title} className={styles.pane} data-active={active} data-drive={folder.server?.drive}
      onFocus={activate} onPointerDown={activate} onKeyDown={keys}
      ref={!server || canReceive(folder, true) ? bridge.bind(selection => paste(folder.id, selection)) : undefined}
      onDragOver={event => {
        if (!uploads.current || !event.dataTransfer.types.includes('Files')) return
        event.preventDefault()
        event.dataTransfer.dropEffect = 'copy'
      }}
      onDrop={event => {
        if (!uploads.current || !event.dataTransfer.files.length) return
        event.preventDefault()
        uploads.current.start(Array.from(event.dataTransfer.files))
      }}
      onPointerMove={drag.move} onPointerUp={drag.finish}
      onLostPointerCapture={drag.clear} onPointerCancel={drag.clear}>
      {split && <button className={styles.paneLabel} onClick={activate}><FileIcon item={folder} />{folder.name}</button>}
      {server && uploadLocation && <Uploads key={`${uploadLocation.share}/${folder.id}`} ref={uploads}
        token={server.token} uploadMiB={uploadLocation.uploadMiB} share={uploadLocation.share} folder={uploadLocation.folder} />}
      {folder.problem ? <div className={styles.state}>
        <p role="alert">{strings[folder.problem]}</p>
        <button onClick={server?.refresh}><Icon name="refresh" />{strings.refresh}</button>
      </div> : folder.denied ? <p className={styles.message} role="alert">{strings.denied}</p> : (
        <div className={styles.list} key={phone ? folder.id : undefined} tabIndex={0} onContextMenu={event => {
          event.preventDefault()
          if (phone) return
          const target = (event.target as Element).closest<HTMLElement>('[data-entry]') ?? event.currentTarget
          context({ target, x: event.clientX, y: event.clientY }, rows.find(row => row.id === target.dataset.entry))
        }}>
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
          <div role="listbox" aria-multiselectable="true" aria-label={folder.name}>
            {rows.map(item => (
              <button key={item.id} role="option" aria-selected={selected.includes(item.id)} aria-label={item.name}
                className={styles.row} title={item.name}
                data-entry={item.id} data-drive={item.kind === 'folder' ? item.server?.drive : undefined}
                ref={item.kind === 'folder' ? bridge.bind(data => paste(item.id, data)) : undefined}
                onPointerDown={event => {
                  if (phone || transferring) return
                  const chosen = selected.includes(item.id) ? picked : [item]
                  if (canPick(chosen, 'copy', !!server)) {
                    drag.begin(event, payload(chosen, canPick(chosen, 'move', !!server) ? 'move' : 'copy'))
                  }
                }}
                onClick={event => {
                  if (phone) return open(item)
                  if (event.detail && drag.suppressClick.current) return
                  event.currentTarget.focus()
                  choose(selection(rows, selected, item, anchor.current, event))
                  if (!event.shiftKey) anchor.current = item.id
                }}
                onDoubleClick={phone ? undefined : () => open(item)}
                onKeyDown={event => {
                  if (event.key === 'Enter') {
                    event.preventDefault()
                    open(item)
                  }
                }}>
                <span><FileIcon item={item} /><span>{item.name}</span></span>
                <span>{item.modified ? date.format(new Date(item.modified)) : '–'}</span>
                <span>{strings[item.kind]}</span>
                <span>{phone && item.kind === 'folder' ? <Icon name="chevron" size={19} /> : size(item, language)}</span>
              </button>
            ))}
          </div>
          {searchMessage ? <p className={styles.message} role={searchMessage === 'failed' ? 'alert' : 'status'}>
            {searchMessages.get(language)[searchMessage]}
          </p> : !rows.length && <p className={styles.message}>{filtered ? strings.noMatch : strings.empty}</p>}
        </div>
      )}
      {drag.hint && createPortal(
        <span className={styles.drop} style={{ left: Math.min(innerWidth - 150, drag.hint.x + 14),
          top: Math.min(innerHeight - 42, drag.hint.y + 14) }}>
          {drag.hint.mode === 'copy' ? strings.copyHere : strings.moveHere}
        </span>, document.body)}
      {menu && (!menu.item || rows.includes(menu.item)) && <ContextMenu origin={menu} close={() => setMenu(undefined)} actions={[
        { label: strings.open, icon: <Icon name="open" />, disabled: !menu.item,
          run: () => { if (menu.item) open(menu.item) } },
        ...(server ? [
          { label: strings.rename, icon: <Icon name="rename" />, shortcut: 'F2',
            disabled: !menu.item?.server?.canRename || picked.length !== 1,
            run: () => { if (menu.item) server.rename(menu.item) } },
          { label: strings.refresh, icon: <Icon name="refresh" />, divider: true, run: server.refresh },
        ] : []),
        { label: strings.cut, icon: <Icon name="cut" />, shortcut: '⌘X', divider: true,
          disabled: !canPick(picked, 'move', !!server), run: () => copy(picked, 'move') },
        { label: strings.copy, icon: <Icon name="copy" />, shortcut: '⌘C',
          disabled: !canPick(picked, 'copy', !!server), run: () => copy(picked, 'copy') },
        { label: pasteLabel, icon: <Icon name="paste" />, shortcut: '⌘V',
          disabled: transferring || !bridge.clipboard || (!!server && !canReceive(menu.item?.kind === 'folder' ? menu.item : folder, true)),
          run: () => paste(menu.item?.kind === 'folder' ? menu.item.id : folder.id) },
        { label: strings.all, icon: <Icon name="select" />, shortcut: '⌘A', divider: true,
          disabled: !rows.length, run: all },
      ]} />}
    </div>
  )
}
