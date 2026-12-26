// Fixed local endpoints only. Consume credentials in memory, never log the handshake.
import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import { cpus, homedir } from 'node:os'
import { join } from 'node:path'
import { createInterface } from 'node:readline'
import { setTimeout as sleep } from 'node:timers/promises'
import { cadenceMs, matrix, resources, timings } from './metrics.mjs'
import { inSafari, withDriver } from './safari.mjs'

const home = join(homedir(), '.runmybox-lima')
assert.equal(process.env.LIMA_HOME, home)
const [, , phase, mode] = process.argv
if (phase === 'preflight') {
  await withDriver(async () => {})
  process.exit(0)
}
assert.ok(['safari', '--quick', '--api-only'].includes(mode))
const safari = mode !== '--api-only'
const steps = matrix(phase, mode === '--quick')
const ssh = spawn('ssh', ['-F', join(home, 'review/ssh.config'), '-T', '-o', 'ControlPath=none',
  '-o', 'ExitOnForwardFailure=yes', ...(safari ? ['-L', '127.0.0.1:8443:127.0.0.1:8443'] : []), 'lima-review',
  'sudo -n python3 -I -u /opt/runmybox-lan/workload/guest.py ' + phase + (safari ? ' safari' : ' --api-only')],
  { stdio: ['pipe', 'pipe', 'inherit'] })
const closed = once(ssh, 'close')
const lines = createInterface({ input: ssh.stdout })[Symbol.asyncIterator]()

async function ask(command) {
  if (command !== undefined) ssh.stdin.write(command + '\n')
  const timer = AbortSignal.timeout(command === undefined ? 90000 : 30000)
  const { done, value } = await Promise.race([lines.next(), once(timer, 'abort').then(() => {
    throw new Error('Workload guest timed out')
  })])
  assert.ok(!done, 'Workload guest disconnected')
  return JSON.parse(value)
}

async function snapshot() {
  const guest = await ask(0)
  const host = [0, 0]
  for (const { times } of cpus()) {
    host[0] += times.idle
    for (const ticks of Object.values(times)) host[1] += ticks
  }
  const [level, usage] = execFileSync('sysctl', ['-n', 'kern.memorystatus_vm_pressure_level', 'vm.swapusage'],
    { encoding: 'utf8' }).split('\n')
  const hostSwap = Number(usage.match(/used =\s*([\d.]+)M/)[1])
  assert.ok(Number.isFinite(hostSwap) && Number.isFinite(Number(level)))
  return { ...guest, host, pressure: Number(level), hostSwap }
}

async function run(interact, bytes) {
  for (const step of steps) {
    const snapshots = [await snapshot()], samples = []
    const started = performance.now()
    for (let i = 0; i < step.rounds; i++) {
      if (step.users) {
        const [peer, browser] = await Promise.all([ask(step.users), interact?.()])
        samples.push({ ...peer, ...browser })
      }
      await sleep(Math.max(0, started + (i + 1) * cadenceMs - performance.now()))
      snapshots.push(await snapshot())
    }
    const seconds = Math.round(performance.now() - started) / 1000
    assert.ok((await ask('verify')).verified)
    const result = { phase, safari, ...step, seconds, ...resources(snapshots),
      ...timings(step, samples, bytes, safari) }
    if (process.env.RUNMYBOX_WORKLOAD_RAW === '1') Object.assign(result, { samples, snapshots })
    console.log(JSON.stringify(result))
    if (step.users === 5) assert.ok((await ask('backup')).backup)
  }
}

try {
  const hello = await ask()
  console.log(phase, hello.bytes, 'bytes SHA-256', hello.sha256)
  if (safari) await inSafari(hello, interact => run(interact, hello.bytes))
  else await run(null, hello.bytes)
} finally {
  ssh.stdin.end()
  const timeout = setTimeout(() => ssh.kill(), 30000)
  const [code] = await closed
  clearTimeout(timeout)
  assert.equal(code, 0, 'Workload guest failed')
}
