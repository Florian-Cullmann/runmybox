import { query, request } from './server'

const chunkSize = 64 * 1024

interface UploadMetadata {
  name: string
  size: number
  sha256: string
}

export interface UploadBatch {
  id: string
  files: (UploadMetadata & { received: number, done: boolean })[]
  changed: boolean
  discarded: boolean
}

export type UploadReason = 'uploadInvalid' | 'uploadMismatch' | 'uploadUnavailable' | 'uploadDestinationChanged'

export class UploadError extends Error {
  constructor(readonly reason: UploadReason) { super(reason) }
}

interface UploadLocation { share: string, folder?: string }

export function uploadClient({ share, folder }: UploadLocation, token: string) {
  const base = 'files/uploads/' + encodeURIComponent(share)
  const send = async (path: string, signal: AbortSignal, body?: object) =>
    (await request(base + path + query(folder), token, signal, body)).json()
  return {
    list: (signal: AbortSignal): Promise<UploadBatch[]> => send('', signal),
    begin: (files: UploadMetadata[], signal: AbortSignal): Promise<UploadBatch> =>
      send('', signal, { id: crypto.randomUUID(), files }),
    append: (batch: string, index: number, offset: number, content: string, signal: AbortSignal): Promise<UploadBatch> =>
      send('/' + encodeURIComponent(batch) + '/chunks', signal, { index, offset, content }),
    discard: (batch: string, signal: AbortSignal): Promise<UploadBatch> =>
      send('/' + encodeURIComponent(batch) + '/discard', signal, {}),
  }
}

async function describe(file: File, signal: AbortSignal, uploadMiB: number): Promise<UploadMetadata> {
  signal.throwIfAborted()
  if (file.size > uploadMiB * 1024 * 1024 || !/^[a-zA-Z0-9_][a-zA-Z0-9_. -]{0,119}$/.test(file.name) || /[. ]$/.test(file.name)) {
    throw new UploadError('uploadInvalid')
  }
  const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', await file.arrayBuffer()))
  signal.throwIfAborted()
  return { name: file.name, size: file.size, sha256: Array.from(digest, byte => byte.toString(16).padStart(2, '0')).join('') }
}

async function encode(slice: Blob) {
  const bytes = new Uint8Array(await slice.arrayBuffer())
  return btoa(Array.from(bytes, byte => String.fromCharCode(byte)).join(''))
}

export async function sendUpload(client: ReturnType<typeof uploadClient>, files: File[], signal: AbortSignal,
                                 update: (batch: UploadBatch) => void, resume?: string, uploadMiB = 1) {
  let batch: UploadBatch
  let local: (File | undefined)[]
  if (resume) {
    const saved = (await client.list(signal)).find(item => item.id === resume)
    if (!saved) throw new UploadError('uploadUnavailable')
    if (saved.changed) throw new UploadError('uploadDestinationChanged')
    batch = saved
    // Verify every remaining file before continuing, even if its offset is
    // zero. A same-name replacement could otherwise produce a mixed upload.
    const byName = new Map(files.map(file => [file.name, file]))
    local = []
    for (const savedFile of batch.files) {
      const file = byName.get(savedFile.name)
      if (!savedFile.done && (!file || file.size !== savedFile.size || (await describe(file, signal, uploadMiB)).sha256 !== savedFile.sha256)) {
        throw new UploadError('uploadMismatch')
      }
      local.push(file)
    }
  } else {
    if (files.length === 0 || files.length > 128) throw new UploadError('uploadInvalid')
    const metadata = []
    for (const file of files) metadata.push(await describe(file, signal, uploadMiB))
    batch = await client.begin(metadata, signal)
    local = files
  }
  update(batch)
  for (const [index, file] of local.entries()) {
    if (!file) continue
    while (!batch.files[index].done) {
      const { received } = batch.files[index]
      const chunk = await encode(file.slice(received, received + chunkSize))
      signal.throwIfAborted()
      const next = await client.append(batch.id, index, received, chunk, signal)
      if (next.discarded || (!next.files[index].done && next.files[index].received <= received)) {
        throw new UploadError('uploadUnavailable')
      }
      batch = next
      update(batch)
    }
  }
}
