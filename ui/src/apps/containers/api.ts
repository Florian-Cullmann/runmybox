export interface Service {
  image: string
  platform: 'linux/arm64'
  environment?: { INTERVAL_SECONDS: string }
}

export interface Definition { services: { app: Service } }

export interface Mappings { volume: '' | 'private', port: number }
export type Operation = 'health' | 'storage'
export type Outcome = 'healthy' | 'mounted' | 'detached'

export interface Diagnostics {
  cpu: number
  memoryMiB: number
  processes: number
  logs: { time: string, event: 'started' | 'created' | 'retained' | 'heartbeat' | 'storageError' }[]
}

export interface Instance {
  id: string
  owner: string
  uid: number
  definition: Definition
  revision: string
  folder: string
  mappings: Mappings
  state: 'running' | 'stopped' | 'revoking' | 'failed'
}

export interface Principal {
  group: boolean
  granted: boolean
  id: string
  name: string
  members: string[]
}

export interface View {
  admin: boolean
  installer: boolean
  sample?: string
  principals?: Principal[]
  installers?: string[]
  instances: Instance[]
}

export type Review = {
  token: string
  action: 'allowUser' | 'allowGroup' | 'removeUser' | 'removeGroup'
  principal: Principal
  instance?: never
  before?: string[]
  after?: string[]
} | {
  token: string
  action: 'grant' | 'revoke' | 'install' | 'start' | 'stop'
  instance: Instance
  principal?: never
} | {
  token: string
  action: 'configure'
  instance: Instance
  mappings: Mappings
  principal?: never
}

export interface Command {
  action: Review['action'] | 'confirm' | 'cancel' | 'validate' | 'inspect' | 'console'
  target?: string
  definition?: string
  folder?: string
  mappings?: Mappings
  operation?: Operation
  token?: string
}

const errors = {
  INVALID_DEFINITION: 'invalid',
  INVALID_MAPPING: 'invalidMapping',
  PORT_BUSY: 'portBusy',
  STORAGE_UNAVAILABLE: 'volumeUnavailable',
  INVALID_REQUEST: 'invalid',
  REVIEW_EXPIRED: 'stale',
  REVOCATION_PENDING: 'pending',
  IMAGE_UNAVAILABLE: 'offline',
  GUEST_FULL: 'full',
  CONTAINERS_DISABLED: 'disabled',
  ACCESS_DENIED: 'denied',
  SIGN_IN_REQUIRED: 'denied',
  INVALID_REQUEST_TOKEN: 'denied',
  SESSION_LOCKED: 'denied',
} as const

export type Failure = typeof errors[keyof typeof errors] | 'unavailable'
interface Result {
  view?: View
  review?: Review
  definition?: Definition
  error?: Failure
  diagnostics?: Diagnostics
  console?: Outcome
}

export async function request(token: string, command: Command | undefined, signal: AbortSignal): Promise<Result> {
  try {
    const response = await fetch('/api/v1/containers', {
      method: command ? 'POST' : 'GET',
      headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
      body: command && JSON.stringify(command),
      signal: AbortSignal.any([signal, AbortSignal.timeout(18000)]),
    })
    const body = await response.json()
    if (response.ok) return body
    return { error: errors[body.code as keyof typeof errors] ?? 'unavailable' }
  } catch {
    return { error: 'unavailable' }
  }
}

export function asText(app: Service) {
  return JSON.stringify({ services: { app } }, null, 2)
}
