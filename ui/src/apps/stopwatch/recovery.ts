import type { WindowSnapshot } from '../../desktop/app'

export function recover({ version, data }: WindowSnapshot) {
  if (version !== 1 || !data || typeof data !== 'object' || Array.isArray(data)) return
  const { elapsed, started } = data
  if (typeof elapsed !== 'number' || !Number.isFinite(elapsed) || elapsed < 0 || elapsed > Number.MAX_SAFE_INTEGER) return
  if (started !== null && (typeof started !== 'number' || !Number.isSafeInteger(started) || started < 0)) return
  return { version, data: { elapsed, started } }
}
