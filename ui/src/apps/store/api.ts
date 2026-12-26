import type { VersionCommand, VersionView } from './versions/model'

export interface Package {
  id: string
  name: string
  version: string
  revision: string
  digest: string
  identity: string
  image: string
  interval: string
  access: { folder: string, destination: string, mode: string, purpose: string }[]
  port?: number
}

export interface Offer extends Package {
  key: string
  block?: string
  accessChanged?: boolean
}

export interface Installation extends Package {
  web?: boolean
  instance: {
    id: string
    owner: string
    folder: string
    state: 'running' | 'stopped' | 'failed' | 'revoking'
    definition: { services: { app: { image: string } } }
  }
  revoked?: boolean
}

export interface View {
  versions?: VersionView
  admin: boolean
  installer: boolean
  stale: boolean
  unavailable: boolean
  offers: Offer[]
  installed: Installation[]
}

export interface Review {
  withdraw: boolean
  installation: Installation
  token: string
}

export type Command =
  | VersionCommand
  | { action: 'install' | 'review', package: string, offer: string, interval?: string }
  | { action: 'withdraw', package: string }
  | { action: 'confirm' | 'cancel', token: string }

const problems = {
  SETTING_REQUIRED: 'choose',
  INVALID_REQUEST: 'changed',
  REVIEW_EXPIRED: 'changed',
  APPROVAL_REQUIRED: 'needsApproval',
  ADMIN_REQUIRED: 'adminOnly',
  ACCESS_UNSUPPORTED: 'accessUnsupported',
  FOLDER_UNAVAILABLE: 'folderUnavailable',
  CATALOG_UNAVAILABLE: 'noCatalog',
  STORE_DISABLED: 'disabled',
  PORT_BUSY: 'portBusy',
  PORT_UNAPPROVED: 'portDenied',
  IDENTITY_UNSUPPORTED: 'unsupported',
  PLATFORM_UNSUPPORTED: 'platform',
  IDENTITY_BUSY: 'identityBusy',
  GUEST_FULL: 'full',
  REVOKED: 'revoked',
  ALREADY_INSTALLED: 'already',
  OTHER_REVISION: 'otherRevision',
  IMAGE_UNAVAILABLE: 'imageMissing',
  INDEX_UNAVAILABLE: 'indexMissing',
  MANIFEST_UNAVAILABLE: 'manifestMissing',
  CONFIG_UNAVAILABLE: 'configMissing',
  LAYER_UNAVAILABLE: 'layerMissing',
  START_FAILED: 'startFailed',
  REVOCATION_PENDING: 'pending',
  ACCESS_DENIED: 'denied',
  SIGN_IN_REQUIRED: 'denied',
  SESSION_LOCKED: 'denied',
  INVALID_REQUEST_TOKEN: 'denied',
} as const

export function problem(code: string) {
  return Object.hasOwn(problems, code) ? problems[code as keyof typeof problems] : 'unavailable'
}

export type Failure = ReturnType<typeof problem>

export async function request(token: string, command: Command | undefined, signal: AbortSignal):
Promise<{ view?: View, review?: Review, error?: Failure }> {
  try {
    const response = await fetch('/api/v1/store', {
      method: command ? 'POST' : 'GET',
      headers: { 'X-CSRF-Token': token, 'Content-Type': 'application/json' },
      body: command && JSON.stringify(command),
      signal: AbortSignal.any([signal, AbortSignal.timeout(18000)]),
    })
    const body = await response.json()
    if (!response.ok) return { error: problem(body.code) }
    if (body.view || body.review) return body
  } catch {
    // An interrupted install may have succeeded. Refresh before any retry.
  }
  return { error: 'unavailable' }
}
