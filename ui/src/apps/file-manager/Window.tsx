import { useContext, useRef, useState } from 'react'
import { Language } from '../../i18n'
import { SessionToken } from '../../desktop/SessionToken'
import { PhoneView } from '../../desktop/phone/view'
import { PhoneNavigation } from './PhoneNavigation'
import { Rename } from './Rename'
import { ServerPreview } from './ServerPreview'
import { refreshFiles, useShares, type FileProblem } from './server'
import { FileIcon, Icon } from './Icon'
import { Listing } from './Listing'
import { messages } from './messages'
import { useTransfer, type Transfer } from '../../desktop/transfer'
import { payload, useSample } from './transfer'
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

function visible(catalog: Catalog, pane: Pane, language: string) {
  const term = pane.query.trim().toLocaleLowerCase(language)
  return catalog.children(location(pane)).filter(entry => entry.name.toLocaleLowerCase(language).includes(term))
}

type Outcome = 'conflict' | 'blocked' | 'moved' | 'added'
interface ManagerProps {
  catalog: Catalog
  server?: { token: string, busy: boolean }
  transfer?(selection: Transfer, destination: string): Outcome
}

export function FileManager({ catalog, transfer, server }: ManagerProps) {
  const phone = useContext(PhoneView)
  const [folders, setFolders] = useState(false)
  const bridge = useTransfer()
  const [notice, setNotice] = useState<Outcome | 'copied' | 'cutReady'>()
  const [renaming, setRenaming] = useState<Entry>()
  const [result, setResult] = useState<FileProblem | 'renamed'>()
  const [previous, setPrevious] = useState(catalog)
  const language = useContext(Language)
  const strings = messages.get(language)
  const manager = useRef<HTMLDivElement>(null)
  const next = useRef(2)
  const [tabs, setTabs] = useState([newTab(1, 'home')])
  const [active, setActive] = useState(1)
  const [toggleSidebar, setToggleSidebar] = useState(false)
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
  const tab = tabs.find(item => item.id === active)!
  const pane = tab.panes[tab.active]
  const folder = catalog.get(location(pane))
  const split = tab.panes.length === 2
  const items = visible(catalog, pane, language)
  const picked = items.filter(item => pane.selections[folder.id]?.includes(item.id))
  const selected = picked[0]
  const phonePreview = phone && tab.preview && picked.length === 1 && selected.kind !== 'folder' ? selected : undefined

  function refresh() {
    setResult(undefined)
    refreshFiles()
  }

  function startRename(item: Entry) {
    if (!server || !item.server?.canRename) return
    setResult(undefined)
    setRenaming(item)
  }

  function copy(entries: Entry[], mode: Transfer['mode']) {
    if (!entries.length) return
    bridge.copy(payload(entries, mode))
    setNotice(mode === 'copy' ? 'copied' : 'cutReady')
  }

  function paste(destination: string, selection = bridge.clipboard) {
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
    if (item.kind !== 'folder') update({ preview: true })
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
      {phone && <div inert={!!renaming}>
        <PhoneNavigation key={folder.id} pane={pane} folder={folder} preview={phonePreview} folders={folders}
          toggleFolders={() => setFolders(!folders)} go={go} closePreview={() => update({ preview: false })}
          filter={query => change(tab.active, { ...pane, query })}
          server={server && { busy: server.busy, refresh, rename: startRename }} />
      </div>}
      {!phone && <div className={styles.navigation} inert={!!renaming}>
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
          <input type="search" placeholder={strings.search} aria-label={strings.filter} value={pane.query}
            onChange={event => change(tab.active, { ...pane, query: event.target.value })} />
        </label>
      </div>}
      {!phone && <div className={styles.tools} inert={!!renaming}>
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
        {server ? <button aria-label={strings.rename} title={strings.rename + ' (F2)'}
          disabled={picked.length !== 1 || !selected?.server?.canRename} onClick={() => startRename(selected)}>
          <Icon name="rename" /><span>{strings.rename}</span>
        </button> : <>
          <button aria-label={strings.cut} title={strings.cut} disabled={!picked.length}
            onClick={() => copy(picked, 'move')}><Icon name="cut" /></button>
          <button aria-label={strings.copy} title={strings.copy} disabled={!picked.length}
            onClick={() => copy(picked, 'copy')}><Icon name="copy" /></button>
          <button aria-label={strings.paste} title={strings.paste} disabled={!bridge.clipboard || folder.denied}
            onClick={() => paste(folder.id)}><Icon name="paste" /></button>
        </>}
        <button aria-label={strings.split} title={strings.split} aria-pressed={split}
          onClick={() => update({ panes: split ? [pane] : [pane, newPane(folder.id)], active: 0 })}>
          <Icon name="split" /><span>{strings.split}</span>
        </button>
        <button aria-label={strings.preview} title={strings.preview} aria-pressed={tab.preview}
          onClick={() => update({ preview: !tab.preview })}>
          <Icon name="preview" /><span>{strings.preview}</span>
        </button>
      </div>}
      <div className={styles.body} inert={!!renaming}>
        {(!phone || (folders && !phonePreview)) && <Sidebar current={folder.id} catalog={catalog} go={id => {
          go(id)
          if (phone) setFolders(false)
          else if (manager.current && manager.current.clientWidth <= 660) setToggleSidebar(false)
        }} />}
        <div className={styles.panes} hidden={phone && (folders || !!phonePreview)}>
          {tab.panes.map((view, index) => (!phone || index === tab.active) && (
            <Listing filtered={!!view.query.trim()} key={`${active}-${index}`} title={index ? strings.secondary : strings.primary}
              folder={catalog.get(location(view))} active={index === tab.active} split={!phone && split}
              entries={visible(catalog, view, language)} selected={view.selections[location(view)] ?? []}
              server={server && { rename: startRename, refresh }}
              bridge={bridge} copy={copy} paste={paste}
              activate={() => { if (index !== tab.active) update({ active: index }) }}
              choose={ids => change(index, select(view, ids))} open={item => open(index, item)} />
          ))}
        </div>
        {tab.preview && (!phone || phonePreview) && (
          <aside className={styles.preview} aria-label={strings.preview} tabIndex={phone ? -1 : undefined}>
            {selected ? (
              <>
                <strong>{selected.name}</strong>
                {server ? <ServerPreview key={selected.id + selected.server?.revision} item={selected} token={server.token} /> :
                  selected.image ? <img src={selected.image} alt={selected.name} /> :
                  <pre>{selected.text ?? strings.unavailable}</pre>}
              </>
            ) : strings.select}
          </aside>
        )}
      </div>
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
      {result && result !== 'renamed' && <div role="alert" className={styles.error}>
        <span>{strings[result]}</span>
        <button onClick={refresh}>{strings.refresh}</button>
        <button aria-label={strings.dismiss} onClick={() => setResult(undefined)}><Icon name="close" /></button>
      </div>}
      <footer>
        {result === 'renamed' ? <span role="status">{strings.renamed}</span> :
          notice ? <span role="status">{strings[notice]}</span> : !folder.denied && !folder.problem && <span>{strings.items} · {items.length} {picked.length > 0 && `  |  ${strings.selected} · ${picked.length}`}</span>}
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
  return <FileManager catalog={view} server={{ token, busy }} />
}

export default function Window() {
  const token = useContext(SessionToken)
  return token ? <LiveFiles key={token} token={token} /> : <SampleFiles />
}

function SampleFiles() {
  const { view, transfer } = useSample()
  return <FileManager catalog={view} transfer={transfer} />
}
