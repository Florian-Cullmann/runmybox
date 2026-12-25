import { useContext, useState } from 'react'
import { Language } from '../../i18n'
import { Icon } from './Icon'
import { messages } from './messages'
import type { Entry, Pane } from './workspace'
import styles from './PhoneNavigation.module.css'

interface NavigationProps {
  pane: Pane
  folder: Entry
  preview?: Entry
  folders: boolean
  toggleFolders(): void
  closePreview(): void
  go(destination: string | number): void
  filter(query: string): void
  server?: { busy: boolean, refresh(): void, rename(item: Entry): void }
}

export function PhoneNavigation({ pane, folder, preview, folders, toggleFolders, closePreview, go, filter, server }: NavigationProps) {
  const t = messages.get(useContext(Language))
  const [search, setSearch] = useState(false)
  const filtering = search || !!pane.query
  return <div className={styles.bar}>
    {preview ? <>
      <button aria-label={t.back} onClick={closePreview}><Icon name="back" size={21} /></button>
      <strong>{t.preview}</strong>
      {server && <button disabled={!preview.server?.canRename} onClick={() => server.rename(preview)}>
        <Icon name="rename" size={19} />{t.rename}
      </button>}
    </> : folders ? <>
      <button aria-label={t.back} onClick={toggleFolders}><Icon name="back" size={21} /></button>
      <strong>{t.folders}</strong>
    </> : filtering ? <>
      <input type="search" autoFocus aria-label={t.filter} placeholder={t.filter} value={pane.query}
        onChange={event => filter(event.target.value)} />
      <button aria-label={t.dismiss} onClick={() => { filter(''); setSearch(false) }}><Icon name="close" size={21} /></button>
    </> : <>
      <button aria-label={t.back} disabled={pane.cursor === 0} onClick={() => go(-1)}><Icon name="back" size={21} /></button>
      <button aria-label={t.up} disabled={!folder.parent} onClick={() => go(folder.parent!)}><Icon name="up" size={21} /></button>
      <button className={styles.folder} aria-label={t.folders} onClick={toggleFolders}>
        <span>{folder.name}</span><Icon name="chevron" />
      </button>
      <button aria-label={t.filter} onClick={() => setSearch(true)}><Icon name="search" size={21} /></button>
    </>}
    {server && <button aria-label={t.refresh} disabled={server.busy} onClick={server.refresh}>
      <Icon name="refresh" size={20} />
    </button>}
  </div>
}
