import { useEffect, useRef, useState } from 'react'
import { sharingChanged } from '../../sharing/messages'
import { documentKind } from '../document-viewer/formats'
import { mediaFormat } from '../media-viewer/formats'
import { catalog, type Entry } from './workspace'
import type { FileSelection } from './transfer'

interface Metadata {
  id: string
  name: string
  directory?: boolean
  size: number
  modified: string
  revision: string
  canRename: boolean
}

export type FileProblem = 'invalid' | 'forbidden' | 'missing' | 'fileConflict' | 'offline' | 'expired' | 'insufficientSpace'

type UploadFileProblem = 'uploadDestinationChanged' | 'uploadBytesDiffer' | 'uploadInvalid'

class UploadFileError extends Error {
  constructor(readonly reason: UploadFileProblem) { super(reason) }
}

class FileError extends Error {
  constructor(readonly reason: FileProblem, readonly conflicts?: string[]) {
    super(reason)
  }
}

export function problem(error: unknown): FileProblem {
  return error instanceof FileError ? error.reason : 'offline'
}

export function uploadProblem(error: unknown): FileProblem | UploadFileProblem {
  return error instanceof UploadFileError ? error.reason : problem(error)
}

export async function request(path: string, token: string, signal: AbortSignal, body?: object) {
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
  if (response.status === 400) {
    if (path.startsWith('files/uploads/')) throw new UploadFileError('uploadInvalid')
    throw new FileError('invalid')
  }
  if (response.status === 403) throw new FileError('forbidden')
  if (response.status === 404) throw new FileError('missing')
  if (response.status === 409) {
    const data = path === 'files/transfer' ? await response.json().catch(() => undefined) : undefined
    const conflicts = data?.conflicts
    throw new FileError('fileConflict', Array.isArray(conflicts) && conflicts.length > 0 &&
      conflicts.every(name => typeof name === 'string') ? conflicts : undefined)
  }
  if (response.status === 507) throw new FileError('insufficientSpace')
  if (response.status === 412) throw new UploadFileError('uploadDestinationChanged')
  if (response.status === 422) throw new UploadFileError('uploadBytesDiffer')
  if (!response.ok) throw new FileError('offline')
  return response
}

function kind(name: string): Entry['kind'] {
  return documentKind(name) ?? mediaFormat(name)?.kind ?? 'binary'
}

export function query(folder?: string, revision?: string) {
  const search = new URLSearchParams()
  if (folder) search.set('folder', folder)
  if (revision) search.set('revision', revision)
  return search.size ? '?' + search : ''
}

export interface UndoOffer { kind: 'rename' | 'move', token: string }

// The review has a bounded, registered tree. Publish metadata in one update
// so split panes, background tabs and the sidebar use the same listing.
export async function loadShares(token: string, signal: AbortSignal, rootName: string) {
  const response = await request('shares', token, signal)
  const shares: string[] = await response.json()
  const policy = response.headers.get('X-RunMyBox-Sharing')
  // Only the isolated persistent LAN review advertises the larger limit.
  const uploadMiB = response.headers.get('X-RunMyBox-Upload-Limit') === '8388608' ? 8 : 1
  const [undoKind, reference] = response.headers.get('X-RunMyBox-Undo')?.split(' ') ?? []
  const undo: UndoOffer | undefined = (undoKind === 'rename' || undoKind === 'move') && reference ?
    { kind: undoKind, token: reference } : undefined
  async function visit(root: Entry): Promise<Entry[]> {
    const { share, folder } = root.server!
    const url = 'shares/' + encodeURIComponent(share) + '/entries' + query(folder)
    try {
      const response = await request(url, token, signal)
      const drive = response.headers.get('X-RunMyBox-Drive') ?? root.server?.drive
      const rows: Metadata[] = await response.json()
      const branches = await Promise.all(rows.map(row => {
        const entry: Entry = {
          id: row.id, name: row.name, parent: root.id, modified: row.modified,
          kind: row.directory ? 'folder' : kind(row.name),
          size: row.directory ? undefined : row.size,
          server: row.directory ? { share, folder: row.id, revision: row.revision, drive } :
            { share, folder, revision: row.revision, canRename: row.canRename, drive },
        }
        return row.directory ? visit(entry) : [entry]
      }))
      return [{ ...root, server: { ...root.server!, drive, uploadMiB } }, ...branches.flat()]
    } catch (error) {
      if (signal.aborted || problem(error) === 'expired') throw error
      const reason = problem(error)
      return [{ ...root, problem: reason === 'missing' || reason === 'forbidden' ? reason : 'offline' }]
    }
  }

  const branches = await Promise.all(shares.map(share => visit({
    id: 'share-' + share, name: share, parent: 'home', modified: '', kind: 'folder', server: { share },
  })))
  return { ...catalog([{ id: 'home', name: rootName, modified: '', kind: 'folder' }, ...branches.flat()]), undo,
    sharing: policy === 'on' ? true : policy === 'off' ? false : undefined }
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

export type TransferChoice = 'keepBoth' | 'skip'

export async function transferFiles(selection: FileSelection, source: Entry, destination: Entry,
                                    choices: ReadonlyMap<string, TransferChoice>, token: string) {
  const items = selection.items.map(({ name, revision }) => ({
    name, revision, keepBoth: name !== undefined && choices.get(name) === 'keepBoth',
  }))
  if (!source?.server || !destination?.server || items.some(item => !item.name || !item.revision)) {
    throw new FileError('missing')
  }
  const location = ({ server }: Entry) => ({ share: server?.share, folder: server?.folder })
  try {
    await request('files/transfer', token, AbortSignal.timeout(10000), {
      mode: selection.mode, source: location(source), destination: location(destination), items,
    })
    return []
  } catch (error) {
    if (error instanceof FileError && error.conflicts) return error.conflicts
    throw error
  } finally {
    // The request may have committed even if the response was lost.
    refreshFiles()
  }
}

export function useShares(token: string, rootName: string) {
  const [view, setView] = useState<Awaited<ReturnType<typeof loadShares>>>()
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
    window.addEventListener(sharingChanged, refresh)
    refresh()
    return () => {
      pending.current?.abort()
      listeners.delete(refresh)
      window.removeEventListener('focus', refresh)
      window.removeEventListener(sharingChanged, refresh)
      channel?.removeEventListener('message', refresh)
      if (!listeners.size) {
        channel?.close()
        channel = undefined
      }
    }
  }, [token, rootName])
  return { view, error, busy }
}
