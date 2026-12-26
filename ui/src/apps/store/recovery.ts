import type { WindowSnapshot } from '../../desktop/app'

export function recoverWeb(snapshot: WindowSnapshot) {
  const { version, data } = snapshot
  if (version === 1 && typeof data === 'string' && /^[A-Z2-7]{26,128}$/.test(data)) return { version, data }
}
