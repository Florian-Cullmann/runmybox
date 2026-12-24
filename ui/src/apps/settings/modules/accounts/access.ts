export interface Folder { id: string, name: string, private: boolean }
export interface User { name: string, admin: boolean, active: boolean }
export interface Group { folder: Folder, members: string[] }

export interface Directory {
  user: string
  folders: Folder[]
  revision?: number
  users?: User[]
  groups?: Group[]
}

export interface Review {
  action: 'membership' | 'enable' | 'disable'
  token: string
  folders: Folder[]
  gain: string[]
  lose: string[]
}

export class AccessError extends Error {
  constructor(public readonly key: 'denied' | 'stale' | 'unavailable' | 'taken' | 'invalid') {
    super(key)
  }
}

export async function request<T>(token: string, path: string, signal: AbortSignal, data?: object): Promise<T> {
  const response = await fetch('/api/v1/access' + path, {
    method: data ? 'POST' : 'GET',
    headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
    body: data ? JSON.stringify(data) : undefined,
    signal: AbortSignal.any([signal, AbortSignal.timeout(10000)]),
  })
  if (response.status === 401) {
    location.replace('/login?expired')
    throw new AccessError('denied')
  }
  if (response.status === 403 || response.status === 404) throw new AccessError('denied')
  if (response.status === 409) {
    const problem = await response.json()
    throw new AccessError(problem.code === 'NAME_TAKEN' ? 'taken' : 'stale')
  }
  if (response.status === 400) throw new AccessError('invalid')
  if (!response.ok) throw new AccessError('unavailable')
  return response.json()
}
