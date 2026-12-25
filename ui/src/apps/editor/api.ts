export interface Buffer {
  text: string
  cursor: number
}

export interface Draft extends Buffer {
  revision: string
  fileRevision: string
}

export interface DocumentState {
  name: string
  fileRevision: string
  saved: string
  drafts: Draft[]
}

export interface FileChoice {
  id: string
  path: string
}

export type Update =
  | { action: 'checkpoint', previous: string, draft: Draft }
  | { action: 'save' | 'discard' | 'choose', previous: string, fileRevision: string, versions: string[] }

export type Failure = 'denied' | 'unsupported' | 'storageFull' | 'unavailable'

class EditorError extends Error {
  constructor(readonly reason: Failure) { super(reason) }
}

export function failure(error: unknown): Failure {
  return error instanceof EditorError ? error.reason : 'unavailable'
}

async function request(path: string, token: string, lifetime: AbortSignal, update?: Update) {
  const response = await fetch('/api/v1/editor/documents' + path, {
    method: update ? 'POST' : 'GET',
    body: update && JSON.stringify(update),
    headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
    signal: AbortSignal.any([lifetime, AbortSignal.timeout(10000)]),
    cache: 'no-store',
  })
  if (response.status === 401 && !lifetime.aborted) location.replace('/login?expired')
  if (response.status === 401 || response.status === 403 || response.status === 404) throw new EditorError('denied')
  if (response.status === 400 || response.status === 422) throw new EditorError('unsupported')
  if (response.status === 507) throw new EditorError('storageFull')
  if (!response.ok && response.status !== 409) throw new EditorError('unavailable')
  return response
}

export async function listFiles(token: string, signal: AbortSignal): Promise<FileChoice[]> {
  return (await request('', token, signal)).json()
}

export async function readDocument(id: string, token: string, signal: AbortSignal): Promise<DocumentState> {
  return (await request('/' + id, token, signal)).json()
}

export async function updateDocument(id: string, token: string, signal: AbortSignal, update: Update) {
  const response = await request('/' + id, token, signal, update)
  const state: DocumentState = await response.json()
  return { state, conflict: response.status === 409 }
}
