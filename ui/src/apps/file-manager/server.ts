import { useEffect, useRef, useState } from 'react'
import { catalog, type Catalog, type Entry } from './workspace'

interface Metadata {
  id: string
  name: string
  directory?: boolean
  size: number
  modified: string
  revision: string
  canRename: boolean
}

export type FileProblem = 'invalid' | 'forbidden' | 'missing' | 'fileConflict' | 'offline' | 'expired'

class FileError extends Error {
  constructor(readonly reason: FileProblem) {
    super(reason)
  }
}

export function problem(error: unknown): FileProblem {
  return error instanceof FileError ? error.reason : 'offline'
}

async function request(path: string, token: string, signal: AbortSignal, body?: object) {
  const response = await fetch('/api/v1/' + path, {
    method: body ? 'POST' : 'GET',
    headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
    signal: AbortSignal.any([signal, AbortSignal.timeout(10000)]),
    body: body && JSON.stringify(body),
    cache: 'no-store',
  })
  if (response.status === 401) {
    window.location.replace('/login?expired')
    throw new FileError('expired')
  }
  if (response.status === 400) throw new FileError('invalid')
  if (response.status === 403) throw new FileError('forbidden')
  if (response.status === 404) throw new FileError('missing')
  if (response.status === 409) throw new FileError('fileConflict')
  if (!response.ok) throw new FileError('offline')
  return response
}

function kind(name: string): Entry['kind'] {
  if (/\.txt$/i.test(name)) return 'text'
  if (/\.csv$/i.test(name)) return 'csv'
  if (/\.(png|jpe?g|webp)$/i.test(name)) return 'image'
  return 'binary'
}

function query(folder?: string, revision?: string) {
  const search = new URLSearchParams()
  if (folder) search.set('folder', folder)
  if (revision) search.set('revision', revision)
  return search.size ? '?' + search : ''
}

// The review has a bounded, registered tree. Publish metadata in one update
// so split panes, background tabs and the sidebar use the same listing.
export async function loadShares(token: string, signal: AbortSignal, rootName: string) {
  const shares: string[] = await (await request('shares', token, signal)).json()
  async function visit(root: Entry): Promise<Entry[]> {
    const { share, folder } = root.server!
    const url = 'shares/' + encodeURIComponent(share) + '/entries' + query(folder)
    try {
      const rows: Metadata[] = await (await request(url, token, signal)).json()
      const branches = await Promise.all(rows.map(row => {
        const entry: Entry = {
          id: row.id, name: row.name, parent: root.id, modified: row.modified,
          kind: row.directory ? 'folder' : kind(row.name),
          size: row.directory ? undefined : row.size,
          server: row.directory ? { share, folder: row.id } :
            { share, folder, revision: row.revision, canRename: row.canRename },
        }
        return row.directory ? visit(entry) : [entry]
      }))
      return [root, ...branches.flat()]
    } catch (error) {
      if (signal.aborted || problem(error) === 'expired') throw error
      const reason = problem(error)
      return [{ ...root, problem: reason === 'missing' || reason === 'forbidden' ? reason : 'offline' }]
    }
  }

  const branches = await Promise.all(shares.map(share => visit({
    id: 'share-' + share, name: share, parent: 'home', modified: '', kind: 'folder', server: { share },
  })))
  return catalog([{ id: 'home', name: rootName, modified: '', kind: 'folder' }, ...branches.flat()])
}

export async function readPreview(item: Entry, token: string, signal: AbortSignal) {
  const { share, folder, revision } = item.server!
  const url = 'shares/' + encodeURIComponent(share) + '/entries/' + encodeURIComponent(item.name)
  const response = await request(url + '/content' + query(folder, revision), token, signal)
  return response.arrayBuffer()
}

// Invalidate other views without broadcasting file names, credentials or bytes.
let channel: BroadcastChannel | undefined
const listeners = new Set<() => void>()
export function refreshFiles() {
  for (const refresh of listeners) refresh()
  channel?.postMessage('refresh')
}

export async function renameFile(item: Entry, newName: string, token: string) {
  const { share, folder, revision } = item.server!
  try {
    await request('files/rename' + query(folder), token, AbortSignal.timeout(10000),
      { share, revision, name: item.name, newName })
  } finally {
    // Refresh even after an uncertain result. Never replay a mutation.
    refreshFiles()
  }
}

export function useShares(token: string, rootName: string) {
  const [view, setView] = useState<Catalog>()
  const [error, setError] = useState<FileProblem>()
  const [busy, setBusy] = useState(true)
  const pending = useRef<AbortController>(null)
  useEffect(() => {
    function refresh() {
      pending.current?.abort()
      const controller = new AbortController()
      pending.current = controller
      const { signal } = controller
      setBusy(true)
      loadShares(token, signal, rootName).then(result => {
        if (signal.aborted) return
        setView(result)
        setError(undefined)
      }, reason => {
        if (signal.aborted) return
        setView(undefined)
        setError(problem(reason))
      }).finally(() => { if (!signal.aborted) setBusy(false) })
    }

    if (typeof BroadcastChannel !== 'undefined') channel ??= new BroadcastChannel('runmybox-files')
    channel?.addEventListener('message', refresh)
    listeners.add(refresh)
    window.addEventListener('focus', refresh)
    refresh()
    return () => {
      pending.current?.abort()
      listeners.delete(refresh)
      window.removeEventListener('focus', refresh)
      channel?.removeEventListener('message', refresh)
      if (!listeners.size) {
        channel?.close()
        channel = undefined
      }
    }
  }, [token, rootName])
  return { view, error, busy }
}
