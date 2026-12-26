import assert from 'node:assert/strict'
import test from 'node:test'
import { cadenceMs, matrix, resources, timings } from './metrics.mjs'

test('both boots exercise 1–5 users with idle samples on each side', () => {
  for (const phase of ['reference', 'restarted']) {
    const steps = matrix(phase)
    assert.deepEqual(steps.map(step => step.users), [0, 1, 2, 3, 4, 5, 0])
    assert.equal(steps[0].stage, 'idle')
    assert.equal(steps.at(-1).stage, 'recovered')
    const active = steps.filter(s => s.users)
    if (phase === 'restarted') {
      assert.ok(active.reduce((ms, s) => ms + s.rounds * cadenceMs, 0) >= 600_000)
    }
  }
  assert.throws(() => matrix('other'))
  assert.throws(() => matrix('restarted', 1))
})

test('the quick Safari check replays the shorter reference on both boots', () => {
  for (const phase of ['reference', 'restarted']) {
    assert.deepEqual(matrix(phase, true), matrix('reference'))
  }
})

test('the private share fits the bounded write count across both boots', () => {
  const transfers = ['reference', 'restarted'].flatMap(phase => matrix(phase)).filter(s => s.users > 1)
  const files = 2 + transfers.reduce((count, s) => count + s.rounds, 0) // note and initial sample
  assert.equal(files, 110)
  assert.ok(files <= 128 && files / 2 < 96)
})

test('use nearest ranks and elapsed transfer time, including slow operations', () => {
  const samples = Array.from({ length: 20 }, (_, i) => ({
    windowMs: i + 1, listMs: i + 6, closeMs: 1, entriesMs: 2, httpsMs: 3, hidden: i < 10,
    writeMs: i % 2 ? 10 : 30, readMs: 10, layoutMs: [4, 5, 6],
  })).reverse()
  const step = { users: 5, rounds: 20 }
  const result = timings(step, samples, 524288)
  assert.deepEqual(result.windowMs, [10, 19])
  assert.deepEqual(result.layoutMs, [5, 6])
  assert.equal(result.hidden, 10)
  assert.equal(result.writeMiBps, 25)
  assert.equal(result.readMiBps, 50)
  assert.throws(() => timings(step, samples.slice(1), 524288))
  assert.throws(() => timings({ ...step, users: 4 }, samples, 524288))
  delete samples[0].readMs
  assert.throws(() => timings(step, samples, 524288))
})

test('resource samples use counter differences, pressure changes and memory extrema', () => {
  const snapshots = [
    { host: [0, 100], cpu: [20, 50], pressure: 1, hostSwap: 80, availableKiB: 3072, swapKiB: 0, stallUs: 1100 },
    { host: [75, 200], cpu: [60, 100], pressure: 2, hostSwap: 79, availableKiB: 2048, swapKiB: 1024, stallUs: 1600 },
  ]
  assert.deepEqual(resources(snapshots), {
    hostBusyPct: 25, guestBusyPct: 20, hostPressure: [1, 2], hostSwapDeltaMiB: -1,
    guestMinAvailableMiB: 2, guestPeakSwapMiB: 1, guestStallMs: .5,
  })
  assert.equal(resources([snapshots[0], { ...snapshots[1], stallUs: 1101 }]).guestStallMs, .001)
  assert.throws(() => resources([snapshots[0], { ...snapshots[1], stallUs: 1099 }]))
  assert.throws(() => resources(snapshots.reverse()))
})

test('only an explicit API-only run can omit all browser measurements', () => {
  const step = { users: 1, rounds: 1 }
  const samples = [{ layoutMs: [], entriesMs: 1, httpsMs: 2 }]
  assert.throws(() => timings(step, samples, 524288))
  assert.deepEqual(timings(step, samples, 524288, false), { entriesMs: [1, 1], httpsMs: [2, 2] })
})
