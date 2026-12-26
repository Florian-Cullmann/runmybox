import type { Package } from '../api'

type Action = 'upgrade' | 'grantUpgrade' | 'rollback' | 'restore'
export type VersionCommand = { action: 'change', offer: string } | { action: Action, token: string }

interface Summary {
  schema: number
  count: number
  interval: number
  hash: string
}

export interface Choice extends Package {
  key: string
  action: Action
  schema: number
  block?: string
}

export interface VersionView {
  id: string
  current: Package
  data: Summary
  healthy: boolean
  canWithdraw?: boolean
  choices: Choice[]
  outcome?: Action | 'blocked' | 'unchanged' | 'pending' | 'withdrawn'
  point?: { at: string, data: Summary }
  review?: { token: string, target: Choice }
}
