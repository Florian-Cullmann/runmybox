import { useContext, useRef, useState } from 'react'
import { Language } from '../../i18n'
import { FileIcon, Icon } from './Icon'
import { Listing } from './Listing'
import { messages } from './messages'
import { useTransfer, type Transfer } from '../../desktop/transfer'
import { payload, useSample } from './transfer'
import { Sidebar } from './Sidebar'
import { location, navigate, newPane, select, type Catalog, type Entry, type Pane } from './workspace'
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
  transfer?(selection: Transfer, destination: string): Outcome
}

export function FileManager({ catalog, transfer }: ManagerProps) {
  const bridge = useTransfer()
  const [notice, setNotice] = useState<Outcome | 'copied' | 'cutReady'>()
  const language = useContext(Language)
  const strings = messages.get(language)
  const manager = useRef<HTMLDivElement>(null)
  const next = useRef(2)
  const [tabs, setTabs] = useState([newTab(1, 'home')])
  const [active, setActive] = useState(1)
  const [toggleSidebar, setToggleSidebar] = useState(false)
  const tab = tabs.find(item => item.id === active)!
  const pane = tab.panes[tab.active]
  const folder = catalog.get(location(pane))
  const split = tab.panes.length === 2
  const items = visible(catalog, pane, language)
  const picked = items.filter(item => pane.selections[folder.id]?.includes(item.id))
  const selected = picked[0]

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
    update({ active: index, panes: tab.panes.map((item, i) => index === i ? value : item) })
  }

  function go(destination: string | number) {
    change(tab.active, navigate(pane, destination))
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
    <div ref={manager} className={styles.manager} data-sidebar={toggleSidebar}>
      <div className={styles.navigation}>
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
        <label className={styles.search}>
          <Icon name="search" />
          <input type="search" placeholder={strings.search} aria-label={strings.filter} value={pane.query}
            onChange={event => change(tab.active, { ...pane, query: event.target.value })} />
        </label>
      </div>
      <div className={styles.tools}>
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
        <button aria-label={strings.cut} title={strings.cut} disabled={!picked.length}
          onClick={() => copy(picked, 'move')}><Icon name="cut" /></button>
        <button aria-label={strings.copy} title={strings.copy} disabled={!picked.length}
          onClick={() => copy(picked, 'copy')}><Icon name="copy" /></button>
        <button aria-label={strings.paste} title={strings.paste} disabled={!bridge.clipboard || folder.denied}
          onClick={() => paste(folder.id)}><Icon name="paste" /></button>
        <button aria-label={strings.split} title={strings.split} aria-pressed={split}
          onClick={() => update({ panes: split ? [pane] : [pane, newPane(folder.id)], active: 0 })}>
          <Icon name="split" /><span>{strings.split}</span>
        </button>
        <button aria-label={strings.preview} title={strings.preview} aria-pressed={tab.preview}
          onClick={() => update({ preview: !tab.preview })}>
          <Icon name="preview" /><span>{strings.preview}</span>
        </button>
      </div>
      <div className={styles.body}>
        <Sidebar current={folder.id} catalog={catalog} go={id => {
          go(id)
          if (manager.current && manager.current.clientWidth <= 660) setToggleSidebar(false)
        }} />
        <div className={styles.panes}>
          {tab.panes.map((view, index) => (
            <Listing filtered={!!view.query.trim()} key={`${active}-${index}`} title={index ? strings.secondary : strings.primary}
              folder={catalog.get(location(view))} active={index === tab.active} split={split}
              entries={visible(catalog, view, language)} selected={view.selections[location(view)] ?? []}
              bridge={bridge} copy={copy} paste={paste}
              activate={() => { if (index !== tab.active) update({ active: index }) }}
              choose={ids => change(index, select(view, ids))} open={item => open(index, item)} />
          ))}
        </div>
        {tab.preview && (
          <aside className={styles.preview} aria-label={strings.preview}>
            {selected ? (
              <>
                <strong>{selected.name}</strong>
                {selected.image ? <img src={selected.image} alt={selected.name} /> :
                  <pre>{selected.text ?? strings.unavailable}</pre>}
              </>
            ) : strings.select}
          </aside>
        )}
      </div>
      <footer>
        {notice ? <span role="status">{strings[notice]}</span> : !folder.denied && <span>{strings.items} · {items.length} {picked.length > 0 && `  |  ${strings.selected} · ${picked.length}`}</span>}
        <span>{strings.sample}</span>
      </footer>
    </div>
  )
}

export default function Window() {
  const { view, transfer } = useSample()
  return <FileManager catalog={view} transfer={transfer} />
}
