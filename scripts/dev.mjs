import { spawnSync } from 'node:child_process'

if (process.argv[2] === '--server') {
  if (process.platform !== 'darwin' || process.arch !== 'arm64') {
    console.error('The optional Debian review requires an Apple silicon Mac. Use npm run dev for the UI.')
    process.exit(1)
  }
  const result = spawnSync('/bin/bash', ['scripts/guest/review.sh', ...process.argv.slice(3)], {
    stdio: 'inherit',
  })
  if (result.error) throw result.error
  process.exitCode = result.status ?? 1
} else {
  await import('./ensure-dependencies.mjs')
  await import(new URL('bin/vite.js', import.meta.resolve('vite/package.json')))
}
