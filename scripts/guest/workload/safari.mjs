// One temporary Safari session. The host checks the guest certificate separately.
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { get } from 'node:https'
import { createServer } from 'node:net'
import { setTimeout as sleep } from 'node:timers/promises'

const site = 'https://127.0.0.1:8443'

// Run inside the real desktop. Measure transitions to observable DOM states,
// excluding WebDriver round trips. No dependency on a foreground animation frame.
function interact(done) {
  const started = performance.now()
  const observer = new MutationObserver(sample)
  const timeout = setTimeout(() => finish({ failed: stage }), 10000)
  let stage = 'window', frame, windowMs, listMs

  function finish(result) {
    clearTimeout(timeout)
    observer.disconnect()
    done(result)
  }
  function sample() {
    if (stage === 'window') {
      frame = document.querySelector('section[data-mode][data-focused=true][aria-label^="File Manager"]')
      if (!frame?.getBoundingClientRect().width) return
      windowMs = performance.now() - started
      stage = 'shares'
    }
    if (stage === 'shares') {
      const row = frame.querySelector('[role=option][aria-label="inbox"]')
      if (!row) return
      stage = 'entries'
      row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))
    }
    if (stage === 'entries') {
      if (!frame.querySelector('[role=option][aria-label="Peer.bin"]')?.getBoundingClientRect().width) return
      listMs = performance.now() - started
      stage = 'close'
      frame.querySelector('header button[aria-label^="Close "]').click()
    }
    if (stage === 'close' && !frame.isConnected) {
      finish({ windowMs, listMs, closeMs: performance.now() - started - listMs, hidden: document.hidden })
    }
  }
  observer.observe(document.body, { childList: true, subtree: true, attributes: true })
  document.querySelector('[data-shortcut="file-manager"]').click()
}

export async function inSafari({ cert, login }, measure) {
  // A fresh tunnel must present the exact self-signed certificate copied over vsock.
  await new Promise((resolve, reject) => {
    get(site + '/login', { ca: cert, timeout: 8000 }, response => {
      response.resume()
      if (response.statusCode !== 200) reject(new Error('Guest login unavailable'))
      else resolve()
    }).on('timeout', function () { this.destroy(new Error('TLS timeout')) }).on('error', reject)
  })
  await withDriver(async (command, execute, waitFor) => {
    await command('/url', { url: site + '/login' })
    await waitFor('input[name=password]')
    assert.equal(await execute('return location.href'), site + '/login')
    await execute(`
      document.querySelector('input[name=username]').value = 'hazel'
      const input = document.querySelector('input[name=password]')
      input.value = arguments[0]
      input.form.requestSubmit()
    `, login)
    await waitFor('[data-shortcut="file-manager"]')
    await execute(`
      if (!document.querySelector('section[data-mode][aria-label^="Notes"]'))
        document.querySelector('[data-shortcut="notes"]').click()
    `)
    await waitFor('section[data-mode][aria-label^="Notes"]')
    await measure(async () => {
      const result = await command('/execute/async', { script: '(' + interact + ')(arguments[0])', args: [] })
      assert.ok(!result.failed, 'Safari stopped at ' + result.failed)
      return result
    })
  })
}

export async function withDriver(check) {
  const reserve = createServer().listen(0, '127.0.0.1')
  await once(reserve, 'listening')
  const { port } = reserve.address()
  reserve.close()
  await once(reserve, 'close')
  const driver = spawn('/usr/bin/safaridriver', ['-p', String(port)], { stdio: 'ignore' })
  const closed = once(driver, 'close')
  let session = ''
  async function command(path, body, method = 'POST') {
    const response = await fetch('http://127.0.0.1:' + port + session + path, {
      method, body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' },
      redirect: 'error', signal: AbortSignal.timeout(20000),
    })
    const { value } = await response.json()
    if (path === '/session' && value?.message?.includes('already paired')) {
      throw new Error('Safari is in use. Leave the other session alone. Retry later or use --api-only.')
    }
    if (!response.ok) throw new Error('SafariDriver ' + path + ' failed (' + value?.error + ')')
    return value
  }
  const execute = (script, ...args) => command('/execute/sync', { script, args })
  async function waitFor(selector) {
    for (let i = 0; i < 80; i++) {
      if (await execute('return !!document.querySelector(arguments[0])', selector)) return
      await sleep(125)
    }
    throw new Error('Missing Safari element ' + selector)
  }

  try {
    for (let i = 0; i < 50; i++) {
      assert.equal(driver.exitCode, null, 'SafariDriver exited. Check Safari automation access.')
      if (await command('/status', undefined, 'GET').catch(() => null)) break
      await sleep(150)
    }
    const { sessionId } = await command('/session', {
      capabilities: { alwaysMatch: { browserName: 'Safari', acceptInsecureCerts: true } },
    })
    assert.ok(sessionId)
    session = '/session/' + sessionId
    await check(command, execute, waitFor)
  } finally {
    try {
      if (session) await command('', undefined, 'DELETE')
    } finally {
      driver.kill()
      await closed
    }
  }
}
