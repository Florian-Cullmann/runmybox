import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'

// Each checkout keeps its own install. Reuse it even when the registry is offline.
const stamp = 'node_modules/.runmybox-install'
const fingerprint = createHash('sha256')
  .update(readFileSync('package.json'))
  .update(readFileSync('package-lock.json'))
  .update(`${process.platform}-${process.arch}-${process.versions.modules}`)
  .digest('hex')

if (!existsSync(stamp) || readFileSync(stamp, 'utf8') !== fingerprint) {
  console.log('Installing locked UI dependencies…')
  execFileSync(process.execPath, [
    process.env.npm_execpath, 'ci', '--include=dev', '--ignore-scripts',
    '--prefer-offline', '--no-audit', '--no-fund',
  ], { stdio: 'inherit' })
  writeFileSync(stamp, fingerprint)
}
