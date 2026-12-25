import type { WindowSnapshot } from '../../desktop/app'

export function documentID(snapshot?: WindowSnapshot) {
  const id = snapshot?.data
  return snapshot?.version === 1 && typeof id === 'string' && /^[A-Z2-7]{26}$/.test(id) ? id : undefined
}

export function recover(snapshot: WindowSnapshot) {
  const id = documentID(snapshot)
  return id ? { version: 1, data: id } : undefined
}
