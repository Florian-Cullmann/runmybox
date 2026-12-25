export interface Entry {
  id: string
  parent?: string
  name: string
  kind: 'folder' | 'text' | 'csv' | 'pdf' | 'image' | 'audio' | 'video' | 'binary'
  modified: string
  denied?: boolean
  server?: { share: string, folder?: string, revision?: string, canRename?: boolean, drive?: string, uploadMiB?: number }
  problem?: 'missing' | 'forbidden' | 'offline'
  text?: string
  image?: string
  size?: number
}

export function catalog(entries: readonly Entry[]) {
  const index = new Map(entries.map(item => [item.id, item]))
  function get(id: string) {
    return index.get(id)!
  }
  function children(parent?: string) {
    if (parent && get(parent).denied) return []
    return entries.filter(item => item.parent === parent)
  }
  function path(folder: string) {
    const chain = [get(folder)]
    while (chain[0].parent) chain.unshift(get(chain[0].parent))
    return chain
  }
  return { entries, get, children, path, has: (id: string) => index.has(id) }
}

export type Catalog = ReturnType<typeof catalog>

export interface ContentFilter {
  term: string
  format: string
}

export interface Pane {
  history: string[]
  cursor: number
  selections: Record<string, string[]>
  query: string
  content?: ContentFilter
}

export const newPane = (folder: string): Pane => ({
  history: [folder], cursor: 0, selections: {}, query: '',
})

export function location(pane: Pane) {
  return pane.history[pane.cursor]
}

export function navigate(pane: Pane, destination: string | number): Pane {
  if (typeof destination === 'number') {
    const cursor = pane.cursor + destination
    return cursor < 0 || cursor >= pane.history.length ? pane : { ...pane, cursor, query: '', content: undefined }
  }
  if (location(pane) === destination) return { ...pane, query: '', content: undefined }
  const history = [...pane.history.slice(0, pane.cursor + 1), destination]
  return { ...pane, history, cursor: history.length - 1, query: '', content: undefined }
}

export function select(pane: Pane, ids: string[]): Pane {
  return { ...pane, selections: { ...pane.selections, [location(pane)]: ids } }
}

// A refresh may withdraw a whole share. Drop inaccessible history and
// selections, falling back to the closest surviving ancestor or Shares.
export function reconcile(pane: Pane, catalog: Catalog): Pane {
  const valid = pane.history.map(id => catalog.has(id))
  const history = pane.history.filter((_, i) => valid[i])
  const selections: Pane['selections'] = {}
  for (const [folder, ids] of Object.entries(pane.selections)) {
    if (!catalog.has(folder)) continue
    selections[folder] = ids.filter(id => catalog.has(id) && catalog.get(id).parent === folder)
  }
  const cursor = valid.slice(0, pane.cursor + 1).filter(Boolean).length - 1
  if (cursor < 0) return newPane('home')
  return { history, cursor, selections, query: valid[pane.cursor] ? pane.query : '',
    content: valid[pane.cursor] ? pane.content : undefined }
}
