import { spawn } from 'node:child_process'
import { once } from 'node:events'

if (process.argv[2] === '--server') {
  if (process.platform !== 'darwin' || process.arch !== 'arm64') {
    console.error('The optional Debian review requires an Apple silicon Mac. Use npm run dev for the UI.')
    process.exit(1)
  }
  const review = spawn('/bin/bash', ['scripts/guest/review.sh', ...process.argv.slice(3)], {
    stdio: 'inherit',
  })
  // Keep the terminal alive until the shell has finished its EXIT cleanup.
  for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
    process.on(signal, () => review.kill(signal))
  }
  const [code] = await once(review, 'exit')
  process.exitCode = code ?? 1
} else {
  await import('./ensure-dependencies.mjs')
  await import(new URL('bin/vite.js', import.meta.resolve('vite/package.json')))
}
