import assert from 'node:assert/strict'

export const cadenceMs = 5000
export function matrix(phase, quick = false) {
  assert.ok(['reference', 'restarted'].includes(phase))
  assert.equal(typeof quick, 'boolean')
  const steps = [1, 2, 3, 4, 5].map(users =>
    ({ stage: 'load', users, rounds: quick || phase === 'reference' ? 3 : 24 }))
  return [{ stage: 'idle', users: 0, rounds: 3 }, ...steps, { stage: 'recovered', users: 0, rounds: 3 }]
}

const round = value => Math.round(value * 100) / 100
const sum = values => values.reduce((a, b) => a + b, 0)
function busy([idle, total], [lastIdle, lastTotal]) {
  const ticks = lastTotal - total
  assert.ok(ticks > 0 && lastIdle >= idle && lastIdle - idle <= ticks, 'Invalid CPU counters')
  return round(100 * (1 - (lastIdle - idle) / ticks))
}

export function resources(snapshots) {
  const first = snapshots[0], last = snapshots.at(-1)
  const stallUs = last.stallUs - first.stallUs
  assert.ok(Number.isSafeInteger(stallUs) && stallUs >= 0, 'Invalid memory stall counter')
  return {
    hostBusyPct: busy(first.host, last.host), guestBusyPct: busy(first.cpu, last.cpu),
    hostPressure: [...new Set(snapshots.map(s => s.pressure))],
    hostSwapDeltaMiB: round(last.hostSwap - first.hostSwap),
    guestMinAvailableMiB: round(Math.min(...snapshots.map(s => s.availableKiB)) / 1024),
    guestPeakSwapMiB: round(Math.max(...snapshots.map(s => s.swapKiB)) / 1024),
    guestStallMs: stallUs / 1000,
  }
}

export function timings({ users, rounds }, samples, bytes, safari = true) {
  assert.equal(samples.length, users ? rounds : 0)
  if (!users) return {}
  for (const sample of samples) {
    assert.equal(sample.layoutMs.length, Math.max(0, users - 2))
    if (safari) assert.ok(sample.listMs >= sample.windowMs && typeof sample.hidden === 'boolean')
  }
  const result = safari ? { hidden: samples.filter(s => s.hidden).length } : {}
  const browser = safari ? ['windowMs', 'listMs', 'closeMs'] : []
  for (const key of [...browser, 'entriesMs', 'httpsMs', 'writeMs', 'readMs', 'layoutMs']) {
    const values = samples.flatMap(s => s[key]).sort((a, b) => a - b)
    if (users === 1 && (key === 'writeMs' || key === 'readMs')) {
      assert.ok(values.every(value => value === undefined))
      continue
    }
    if (!values.length) continue
    assert.ok(values.every(value => Number.isFinite(value) && value >= 0), 'Missing latency ' + key)
    result[key] = [.5, .95].map(q => round(values[Math.ceil(q * values.length) - 1]))
    if (['readMs', 'writeMs'].includes(key)) {
      assert.ok(sum(values) > 0)
      result[key.replace('Ms', 'MiBps')] = round(1000 * bytes * rounds / (1024 ** 2 * sum(values)))
    }
  }
  return result
}
