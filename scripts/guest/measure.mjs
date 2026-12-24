// One five-minute sample. The review launcher owns the VM and its lifetime.
import { execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import { cpus, homedir } from 'node:os'
import { join } from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'

const phase = process.argv[2]
if (process.env.LIMA_HOME !== join(homedir(), '.runmybox-lima') ||
    !['stopped', 'idle', 'busy', 'recovered'].includes(phase)) {
  throw new Error('Start measurements with npm run dev -- --server measure.')
}
const guest = ['shell', '--workdir', '/', 'review']
const output = (cmd, ...args) => execFileSync(cmd, args, { encoding: 'utf8' }).trim()
const sum = numbers => numbers.reduce((a, b) => a + b, 0)
const round = value => Math.round(value * 100) / 100

function hostCPU() {
  const ticks = cpus().map(cpu => cpu.times)
  return [sum(ticks.map(t => t.idle)), sum(ticks.map(t => sum(Object.values(t))))]
}

function guestCPU() {
  if (phase === 'stopped') return
  const line = output('limactl', ...guest, 'head', '-1', '/proc/stat')
  const ticks = line.split(/\s+/).slice(1, 9).map(Number)
  return [ticks[3] + ticks[4], sum(ticks)]
}

function busyPercent(before, after) {
  return round(100 * (1 - (after[0] - before[0]) / (after[1] - before[1])))
}

function snapshot() {
  const swap = output('sysctl', '-n', 'vm.swapusage').match(/used =\s*([\d.]+)M/)
  if (!swap) throw new Error('Unrecognized swap usage')
  return {
    cpu: hostCPU(),
    pressure: Number(output('sysctl', '-n', 'kern.memorystatus_vm_pressure_level')),
    swap: Number(swap[1]),
    disk: parseInt(output('du', '-sk', process.env.LIMA_HOME), 10) / 1024,
  }
}

async function workload() {
  // Pace real 1 MiB copies to keep writes bounded even on very fast storage.
  const child = spawn('limactl', [...guest, 'sudo', '-n', 'unshare', '--net', '--',
    'runuser', '-u', 'robin', '--', 'bash', '-ec', `
      cd /srv/review
      mkdir Home/Empty/copies
      count=0
      while (( SECONDS < 300 )); do
        cp --reflink=never 'Field team/Transfers/Sample.bin' Home/Empty/copies/partial
        cmp 'Field team/Transfers/Sample.bin' Home/Empty/copies/partial
        mv -f Home/Empty/copies/{partial,complete}
        count=$((count + 1))
        sleep 0.25
      done
      echo "Verified $count copies."
    `], { stdio: ['ignore', 'inherit', 'inherit'] })
  const [code] = await once(child, 'close')
  if (code !== 0) throw new Error('Guest copy loop failed')
}

console.log('Sampling ' + phase + ' for five minutes…')
const guestStart = guestCPU()
const start = performance.now()
const samples = [snapshot()]
const copies = phase === 'busy' ? workload() : null
for (let n = 1; n <= 60; n++) {
  await sleep(start + n * 5000 - performance.now())
  samples.push(snapshot())
}
const seconds = round((performance.now() - start) / 1000)
await copies
const guestEnd = guestCPU()
const first = samples[0], last = samples.at(-1)
console.log(JSON.stringify({
  phase, seconds,
  hostBusyPct: busyPercent(first.cpu, last.cpu),
  guestBusyPct: guestStart ? busyPercent(guestStart, guestEnd) : null,
  pressureLevels: [...new Set(samples.map(s => s.pressure))],
  swapChangeMiB: round(last.swap - first.swap),
  diskStartMiB: round(first.disk), diskEndMiB: round(last.disk),
  diskPeakMiB: round(Math.max(...samples.map(s => s.disk))),
}))
