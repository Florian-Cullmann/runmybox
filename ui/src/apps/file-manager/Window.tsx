import { useContext, useRef, useState } from 'react'
import { Language } from '../../i18n'
import { SessionToken } from '../../desktop/SessionToken'
import { PhoneView } from '../../desktop/phone/view'
import { PhoneNavigation } from './PhoneNavigation'
import { ContentSearch, ContentToggle, searchMessages } from './search/ContentSearch'
import { useSearch } from './search/search'
import { Rename } from './Rename'
import { actionMessages, useFileActions, type ActionNotice, type ActionProblem } from './actions/FileActions'
import { ShareLink, ShareButton } from './sharing/ShareLink'
import { ServerPreview } from './ServerPreview'
import { TransferConflicts } from './TransferConflicts'
import { problem, refreshFiles, transferFiles, useShares, type UndoOffer, type TransferChoice } from './server'
import { FileIcon, Icon } from './Icon'
import { Listing } from './Listing'
import { messages } from './messages'
import { useTransfer, type Transfer } from '../../desktop/transfer'
import { canPick, canReceive, payload, useSample, type FileSelection } from './transfer'
import { Sidebar } from './Sidebar'
import { location, navigate, newPane, reconcile, select, type Catalog, type Entry, type Pane } from './workspace'
import styles from './Window.module.css'

interface Tab {
  id: number
  panes: Pane[]
  active: number
  preview: boolean
}

function newTab(id: number, folder: string): Tab {
  return { id, panes: [newPane(folder)], active: 0, preview: false }
}

function visible(catalog: Catalog, pane: Pane, language: string, search: ReturnType<typeof useSearch>) {
  const term = pane.query.trim().toLocaleLowerCase(language)
  return catalog.children(location(pane)).filter(entry =>
    (!search || search.ids?.has(entry.id)) && entry.name.toLocaleLowerCase(language).includes(term))
}

type Outcome = 'conflict' | 'blocked' | 'moved' | 'added'
interface ConflictReview {
  selection: FileSelection
  destination: string
  names: string[]
  choices: ReadonlyMap<string, TransferChoice>
}

interface ManagerProps {
  catalog: Catalog
  server?: { token: string, busy: boolean, undo?: UndoOffer, sharing?: boolean }
  transfer?(selection: Transfer, destination: string): Outcome
}

export function FileManager({ catalog, transfer, server }: ManagerProps) {
  const phone = useContext(PhoneView)
  const [folders, setFolders] = useState(false)
  const bridge = useTransfer()
  const [notice, setNotice] = useState<Outcome | ActionNotice | 'copied' | 'cutReady' | 'itemsCopied' | 'itemsMoved'>()
  const [renaming, setRenaming] = useState<Entry>()
  const [sharing, setSharing] = useState<Entry>()
  const [result, setResult] = useState<ActionProblem | 'renamed'>()
  const [conflicts, setConflicts] = useState<ConflictReview>()
  const [transferring, setTransferring] = useState<Transfer['mode']>()
  const pending = useRef(false)
  const [previous, setPrevious] = useState(catalog)
  const language = useContext(Language)
  const strings = { ...messages.get(language), ...actionMessages.get(language) }
  const manager = useRef<HTMLDivElement>(null)
  const actions = useFileActions(server?.token, (error, notice) => {
    setResult(error)
    setNotice(notice)
    requestAnimationFrame(() => manager.current?.querySelector<HTMLElement>('[data-active=true] [tabindex="0"]')?.focus())
  })
  const next = useRef(2)
  const [tabs, setTabs] = useState([newTab(1, 'home')])
  const [active, setActive] = useState(1)
  const [previewRequest, setPreviewRequest] = useState(0)
  const [toggleSidebar, setToggleSidebar] = useState(false)
  const tab = tabs.find(item => item.id === active)!
  const searches = [useSearch(catalog, tab.panes[0], server), useSearch(catalog, tab.panes[1], server)]
  if (previous !== catalog) {
    setPrevious(catalog)
    if (server) {
      setTabs(tabs.map(item => ({ ...item, panes: item.panes.map(view => reconcile(view, catalog)) })))
      if (renaming) {
        const current = catalog.get(renaming.id)?.server
        if (!current?.canRename || current.revision !== renaming.server?.revision) {
          setRenaming(undefined)
          setResult(current && !current.canRename ? 'forbidden' : 'missing')
        }
      }
      return null
    }
  }
  const pane = tab.panes[tab.active]
  const folder = catalog.get(location(pane))
  const canSearch = !!server && !!folder.server && !folder.problem
  const split = tab.panes.length === 2
  const items = visible(catalog, pane, language, searches[tab.active])
  const picked = items.filter(item => pane.selections[folder.id]?.includes(item.id))
  const selected = picked[0]
  const phonePreview = phone && tab.preview && picked.length === 1 && selected.kind !== 'folder' ? selected : undefined
  const modal = !!renaming || !!conflicts || !!sharing || actions.modal
  const shareTarget = picked.length === 0 ? folder : picked.length === 1 ? selected : undefined
  const shareButton = server?.sharing !== undefined && <ShareButton target={shareTarget}
    disabled={!!transferring || server.busy} open={setSharing} />
  const fileActions = server && actions.buttons(picked, folder, server.undo, !!transferring || server.busy)
  const pasteLabel = server && bridge.clipboard ? strings[bridge.clipboard.mode === 'copy' ? 'pasteCopy' : 'pasteMove'] : strings.paste

  function refresh() {
    setResult(undefined)
    refreshFiles()
  }

  function startRename(item: Entry) {
    if (!server || !item.server?.canRename || pending.current) return
    setResult(undefined)
    setRenaming(item)
  }

  function copy(entries: Entry[], mode: Transfer['mode']) {
    if (!canPick(entries, mode, !!server)) return
    bridge.copy(payload(entries, mode))
    setResult(undefined)
    setNotice(mode === 'copy' ? 'copied' : 'cutReady')
  }

  function closeConflicts() {
    setConflicts(undefined)
    requestAnimationFrame(() => manager.current?.querySelector<HTMLElement>('[data-active=true] [tabindex="0"]')?.focus())
  }

  async function sendTransfer(selection: FileSelection, destination: string,
                              choices: ReadonlyMap<string, TransferChoice> = new Map()) {
    if (!server || pending.current) return
    const target = catalog.get(destination)
    setResult(undefined)
    if (!canReceive(target, true) || (selection.mode === 'move' && destination === selection.source) ||
        catalog.path(destination).some(folder => selection.items.some(item => item.id === folder.id))) {
      setNotice('blocked')
      if (conflicts) closeConflicts()
      return
    }
    const items = selection.items.filter(item => choices.get(item.name ?? '') !== 'skip')
    if (!items.length) {
      closeConflicts()
      return
    }
    pending.current = true
    setTransferring(selection.mode)
    setNotice(undefined)
    try {
      const names = await transferFiles({ ...selection, items }, catalog.get(selection.source), target, choices, server.token)
      if (names.length) {
        setConflicts({ selection, destination, names, choices })
        return
      }
      if (conflicts) closeConflicts()
      if (selection.mode === 'move') {
        const skipped = selection.items.filter(item => !items.includes(item))
        bridge.copy(current => current === selection ? (skipped.length ? { ...selection, items: skipped } : undefined) : current)
      }
      setNotice(selection.mode === 'copy' ? 'itemsCopied' : 'itemsMoved')
    } catch (error) {
      if (conflicts) closeConflicts()
      setResult(problem(error))
    } finally {
      pending.current = false
      setTransferring(undefined)
    }
  }

  function paste(destination: string, selection = bridge.clipboard) {
    if (server && selection) {
      void sendTransfer(selection, destination)
      return
    }
    if (!selection || !transfer) return
    const result = transfer(selection, destination)
    setNotice(result)
    if (result === 'moved' && selection === bridge.clipboard) bridge.copy(undefined)
  }

  function update(patch: Partial<Tab>) {
    setTabs(current => current.map(item => item.id === active ? { ...item, ...patch } : item))
  }

  function change(index: number, value: Pane) {
    setNotice(undefined)
    setResult(undefined)
    update({ active: index, panes: tab.panes.map((item, i) => index === i ? value : item) })
  }

  function go(destination: string | number) {
    change(tab.active, navigate(pane, destination))
    if (phone) update({ preview: false })
  }

  function open(index: number, item: Entry) {
    const current = select(tab.panes[index], [item.id])
    change(index, item.kind === 'folder' ? navigate(current, item.id) : current)
    if (item.kind !== 'folder') {
      // Reopening an already selected file must check access again.
      setPreviewRequest(value => value + 1)
      update({ preview: true })
    }
  }

  function addTab() {
    const fresh = newTab(next.current++, folder.id)
    setTabs([...tabs, fresh])
    setActive(fresh.id)
  }

  function closeTab(id: number) {
    const remaining = tabs.filter(item => item.id !== id)
    setTabs(remaining)
    if (active === id) setActive(remaining.at(-1)!.id)
  }

  return (
    <div ref={manager} className={styles.manager} data-sidebar={toggleSidebar} data-phone={phone || undefined}>
      {phone && <div inert={modal}>
        <PhoneNavigation key={folder.id} pane={pane} folder={folder} preview={phonePreview} folders={folders}
          toggleFolders={() => setFolders(!folders)} go={go} closePreview={() => update({ preview: false })}
          filter={(query, content) => change(tab.active, { ...pane, query, content })}
          server={server && { busy: server.busy, refresh, rename: startRename }} />
      </div>}
      {!phone && <div className={styles.navigation} inert={modal}>
        <button aria-label={strings.folders} title={strings.folders} onClick={() => setToggleSidebar(!toggleSidebar)}>
          <Icon name="sidebar" />
        </button>
        <button aria-label={strings.back} disabled={pane.cursor === 0} onClick={() => go(-1)}><Icon name="back" /></button>
        <button aria-label={strings.forward} disabled={pane.cursor === pane.history.length - 1} onClick={() => go(1)}>
          <Icon name="forward" />
        </button>
        <button aria-label={strings.up} disabled={!folder.parent} onClick={() => go(folder.parent!)}><Icon name="up" /></button>
        <div className={styles.path} role="group" aria-label={strings.path}>
          {catalog.path(folder.id).map(item => (
            <button key={item.id} onClick={() => go(item.id)} title={item.name}>
              {item.parent ? <Icon name="chevron" size={13} /> : <FileIcon item={item} />}
              <span>{item.name}</span>
            </button>
          ))}
        </div>
        {server && <button aria-label={strings.refresh} title={strings.refresh} disabled={server.busy}
          onClick={refresh}><Icon name="refresh" /></button>}
        <label className={styles.search}>
          <Icon name="search" />
          <input type="search" placeholder={canSearch ? searchMessages.get(language).name : strings.search}
            aria-label={canSearch ? searchMessages.get(language).name : strings.filter} value={pane.query}
            onChange={event => change(tab.active, { ...pane, query: event.target.value })} />
        </label>
        {canSearch && <ContentToggle value={pane.content} change={content => change(tab.active, { ...pane, content })} />}
      </div>}
      {canSearch && pane.content && !(phone && (folders || phonePreview)) && <div inert={modal}>
        <ContentSearch value={pane.content} change={content => change(tab.active, { ...pane, content })} />
      </div>}
      {!phone && <div className={styles.tools} inert={modal}>
        <div className={styles.tabs}>
          {tabs.map(item => {
            const current = catalog.get(location(item.panes[item.active]))
            return (
              <div key={item.id} data-current={item.id === active}>
                <button aria-pressed={item.id === active} onClick={() => setActive(item.id)}>
                  <FileIcon item={current} /><span>{current.name}</span>
                </button>
                {tabs.length > 1 && <button aria-label={`${strings.closeTab} ${current.name}`} onClick={() => closeTab(item.id)}>
                  <Icon name="close" size={14} />
                </button>}
              </div>
            )
          })}
        </div>
        <button aria-label={strings.newTab} title={strings.newTab} onClick={addTab}><Icon name="plus" /></button>
        {server && <button aria-label={strings.rename} title={strings.rename + ' (F2)'}
          disabled={!!transferring || picked.length !== 1 || !selected?.server?.canRename} onClick={() => startRename(selected)}>
          <Icon name="rename" /><span>{strings.rename}</span>
        </button>}
        {shareButton}
        {fileActions}
        <button aria-label={strings.cut} title={strings.cut} disabled={!canPick(picked, 'move', !!server)}
          onClick={() => copy(picked, 'move')}><Icon name="cut" /></button>
        <button aria-label={strings.copy} title={strings.copy} disabled={!canPick(picked, 'copy', !!server)}
          onClick={() => copy(picked, 'copy')}><Icon name="copy" /></button>
        <button aria-label={pasteLabel} title={pasteLabel} disabled={!!transferring || !bridge.clipboard || !canReceive(folder, !!server)}
          onClick={() => paste(folder.id)}><Icon name="paste" /></button>
        <button aria-label={strings.split} title={strings.split} aria-pressed={split}
          onClick={() => update({ panes: split ? [pane] : [pane, newPane(folder.id)], active: 0 })}>
          <Icon name="split" /><span>{strings.split}</span>
        </button>
        <button aria-label={strings.preview} title={strings.preview} aria-pressed={tab.preview}
          onClick={() => update({ preview: !tab.preview })}>
          <Icon name="preview" /><span>{strings.preview}</span>
        </button>
      </div>}
      {phone && server && !folders && (phonePreview || server.undo || shareButton && shareTarget?.server) &&
        <div className={styles.tools} inert={modal}>{shareButton}{fileActions}</div>}
      <div className={styles.body} inert={modal}>
        {(!phone || (folders && !phonePreview)) && <Sidebar current={folder.id} catalog={catalog} go={id => {
          go(id)
          if (phone) setFolders(false)
          else if (manager.current && manager.current.clientWidth <= 660) setToggleSidebar(false)
        }} />}
        <div className={styles.panes} hidden={phone && (folders || !!phonePreview)}>
          {tab.panes.map((view, index) => (!phone || index === tab.active) && (
            <Listing filtered={!!view.query.trim() || !!view.content} key={`${active}-${index}`} title={index ? strings.secondary : strings.primary}
              folder={catalog.get(location(view))} active={index === tab.active} split={!phone && split}
              searchMessage={searches[index]?.message}
              entries={visible(catalog, view, language, searches[index])} selected={view.selections[location(view)] ?? []}
              server={server && { token: server.token, rename: startRename, refresh }}
              bridge={bridge} copy={copy} paste={paste} pasteLabel={pasteLabel} transferring={!!transferring}
              activate={() => { if (index !== tab.active) update({ active: index }) }}
              choose={ids => change(index, select(view, ids))} open={item => open(index, item)} />
          ))}
        </div>
        {tab.preview && (!phone || phonePreview) && (
          <aside className={styles.preview} aria-label={strings.preview} tabIndex={phone ? -1 : undefined}>
            {selected && server ? (
              <ServerPreview key={[tab.id, tab.active, previewRequest, selected.id, selected.server?.revision].join(':')}
                item={selected} token={server.token} />
            ) : selected ? (
              <>
                <strong>{selected.name}</strong>
                {selected.image ? <img src={selected.image} alt={selected.name} /> :
                  <pre>{selected.text ?? strings.unavailable}</pre>}
              </>
            ) : strings.select}
          </aside>
        )}
      </div>
      {actions.overlay}
      {server && sharing && <ShareLink item={sharing} token={server.token} enabled={!!server.sharing}
        close={() => setSharing(undefined)} />}
      {server && renaming && <Rename item={renaming} token={server.token} finish={outcome => {
        setRenaming(undefined)
        setResult(outcome)
        requestAnimationFrame(() => {
          const pane = manager.current?.querySelector('[data-active=true]')
          if (phone && phonePreview) {
            manager.current?.querySelector<HTMLElement>('aside')?.focus()
            return
          }
          const target = pane?.querySelector<HTMLElement>('[aria-selected=true]') ?? pane?.querySelector('button')
          target?.focus()
        })
      }} />}
      {conflicts && <TransferConflicts key={conflicts.names.join('\n')} names={conflicts.names}
        mode={conflicts.selection.mode} busy={!!transferring} cancel={closeConflicts}
        submit={choices => { void sendTransfer(conflicts.selection, conflicts.destination, new Map([...conflicts.choices, ...choices])) }} />}
      {result && result !== 'renamed' && <div role="alert" className={styles.error}>
        <span>{strings[result]}</span>
        <button onClick={refresh}>{strings.refresh}</button>
        <button aria-label={strings.dismiss} onClick={() => setResult(undefined)}><Icon name="close" /></button>
      </div>}
      <footer>
        {transferring ? <span role="status">{strings[transferring === 'copy' ? 'copying' : 'moving']}</span> :
          result === 'renamed' ? <span role="status">{strings.renamed}</span> :
          notice ? <span role="status">{strings[notice]}</span> : !folder.denied && !folder.problem && !searches[tab.active]?.message &&
            <span>{strings.items} · {items.length} {picked.length > 0 && `  |  ${strings.selected} · ${picked.length}`}</span>}
        <span>{server ? server.busy ? strings.loading : strings.server : strings.sample}</span>
      </footer>
    </div>
  )
}

function LiveFiles({ token }: { token: string }) {
  const strings = messages.get(useContext(Language))
  const phone = useContext(PhoneView)
  const { view, error, busy } = useShares(token, strings.shares)
  if (!view) return <div className={styles.manager} data-phone={phone || undefined}>
    <div className={styles.state}>
      {error ? <>
        <p role="alert">{strings[error]}</p>
        <button disabled={busy} onClick={refreshFiles}><Icon name="refresh" />{strings.refresh}</button>
      </> : <p role="status">{strings.loading}</p>}
    </div>
  </div>
  return <FileManager catalog={view} server={{ token, busy, undo: view.undo, sharing: view.sharing }} />
}

export default function Window() {
  const token = useContext(SessionToken)
  return token ? <LiveFiles key={token} token={token} /> : <SampleFiles />
}

function SampleFiles() {
  const { view, transfer } = useSample()
  return <FileManager catalog={view} transfer={transfer} />
}
