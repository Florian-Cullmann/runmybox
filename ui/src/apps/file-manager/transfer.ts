import { useSyncExternalStore } from 'react'
import type { Transfer } from '../../desktop/transfer'
import { sample } from './sample'
import { catalog, type Catalog, type Entry } from './workspace'

export interface FileSelection extends Transfer {
  drive?: string
  items: (Transfer['items'][number] & { name?: string, revision?: string })[]
}

export function payload(entries: Entry[], mode: Transfer['mode']): FileSelection {
  return {
    mode,
    source: entries[0].parent!,
    drive: entries[0].server?.drive,
    items: entries.map(({ id, text, name, server }) => server ? { id, name, revision: server.revision } : { id, text }),
  }
}

export function dropMode(source: FileSelection, target: Element): Transfer['mode'] {
  const drive = target.getAttribute('data-drive')
  return source.drive && drive && source.drive !== drive ? 'copy' : source.mode
}

export function canPick(entries: Entry[], mode: Transfer['mode'], server: boolean) {
  return entries.length > 0 && (!server || entries.every(item => !item.problem &&
    !!item.server?.revision && (mode === 'copy' || item.kind === 'folder' || item.server.canRename)))
}

export function canReceive(folder: Entry, server: boolean) {
  return !!folder && folder.kind === 'folder' && !folder.denied && !folder.problem && (!server || !!folder.server)
}

// Validate the whole selection before publishing any changes to the sample view.
export function apply(source: Catalog, selection: Transfer, destination: string) {
  const target = source.get(destination)
  const parent = source.get(selection.source)
  const items = selection.items.map(item => source.get(item.id))
  const ids = new Set(items.map(item => item?.id))
  if (!target || target.kind !== 'folder' || target.denied || !parent || parent.denied ||
      !items.length || items.length !== ids.size || items.some(item => !item || item.denied || item.parent !== parent.id) ||
      source.path(destination).some(item => ids.has(item.id))) return 'blocked'

  const names = new Set(source.children(destination).map(item => item.name.toLowerCase()))
  if (items.some(item => names.has(item.name.toLowerCase()))) return 'conflict'
  if (selection.mode === 'move') {
    return catalog(source.entries.map(item => ids.has(item.id) ? { ...item, parent: destination } : item))
  }

  const entries = [...source.entries]
  function clone(item: Entry, folder: string) {
    const id = 'copy-' + entries.length
    entries.push({ ...item, parent: folder, id })
    for (const child of source.children(item.id)) clone(child, id)
  }
  for (const item of items) clone(item, destination)
  return catalog(entries)
}

// Windows observe the same in-memory drive. No navigation or selection state is shared.
let current = sample
const listeners = new Set<() => void>()

function subscribe(notify: () => void) {
  listeners.add(notify)
  return () => { listeners.delete(notify) }
}

export function useSample() {
  const view = useSyncExternalStore(subscribe, () => current)
  function transfer(selection: Transfer, destination: string) {
    const result = apply(current, selection, destination)
    if (typeof result === 'string') return result
    current = result
    listeners.forEach(notify => notify())
    return selection.mode === 'copy' ? 'added' as const : 'moved' as const
  }
  return { view, transfer }
}
