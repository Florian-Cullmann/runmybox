import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Preview } from '../Preview'
import { messages } from '../desktop/messages'
import type { RegisteredApp } from '../desktop/registry'
import { SessionLock, SessionToken, SessionUser } from '../desktop/SessionToken'
import { channelName, endpoint, leaveDesktop } from './access'
import { loadLayout, type LayoutIssue, type LayoutSession } from './layout'
import { SignIn } from './SignIn'

interface Session { user: string, csrf: string, remainingMs: number }

export function ServerDesktop({ apps }: { apps: readonly RegisteredApp[] }) {
  if (location.pathname === '/login') {
    const setup = document.querySelector<HTMLMetaElement>('meta[name=runmybox-setup]')?.content
    if (setup) return <SignIn token={setup} setup />
    const unlock = document.querySelector<HTMLMetaElement>('meta[name=runmybox-unlock]')?.content
    if (unlock) return <SignIn token={unlock} locked />
    const token = document.querySelector<HTMLMetaElement>('meta[name=runmybox-login]')?.content
    return <SignIn token={token} issue={!token ? 'unavailable'
      : new URLSearchParams(location.search).has('expired') ? 'expired' : undefined} />
  }
  return <AuthenticatedDesktop apps={apps} />
}

export function AuthenticatedDesktop({ apps }: { apps: readonly RegisteredApp[] }) {
  const [session, setSession] = useState<Session & { layout: LayoutSession }>()
  const [layoutIssue, setLayoutIssue] = useState<LayoutIssue>()
  const [failure, setFailure] = useState<'unavailable' | 'denied' | 'signOutFailed' | 'lockFailed'>()
  const [leaving, setLeaving] = useState(false)
  const [reconnecting, setReconnecting] = useState(false)
  const controller = useRef<AbortController | null>(null)
  const channel = useRef<BroadcastChannel | null>(null)

  useLayoutEffect(() => {
    // Cover portals in document.body as well as the inert workspace.
    if (reconnecting && session && !failure && !leaving) document.body.style.visibility = 'hidden'
    else if (failure || (session && !document.hidden)) document.body.style.visibility = ''
  }, [session, failure, leaving, reconnecting])

  useEffect(() => {
    const lifetime = new AbortController()
    controller.current = lifetime
    const tabs = new BroadcastChannel(channelName)
    channel.current = tabs
    let lockTimeout: number
    tabs.onmessage = event => {
      if (event.data === 'locking' || event.data === 'lock-failed') {
        lifetime.abort()
        setLeaving(true)
        window.clearTimeout(lockTimeout)
        // The requesting tab may disappear before it can confirm the lock.
        if (event.data === 'locking') lockTimeout = window.setTimeout(() => setFailure('lockFailed'), 11000)
        else setFailure('lockFailed')
        return
      }
      if (event.data !== 'signed-out' && event.data !== 'signed-in' && event.data !== 'locked') return
      window.clearTimeout(lockTimeout)
      lifetime.abort()
      setSession(undefined)
      if (event.data === 'signed-in') location.reload()
      else location.replace('/login')
    }
    const { signal } = lifetime
    let timeout: number
    let retry: number
    let suspended = false
    let deadline = 0
    let lastActivity = performance.now()
    let current: Session | undefined
    let layout: LayoutSession | undefined
    let pending = false
    let recheck = false

    function revoke() {
      lifetime.abort()
      setSession(undefined)
      location.replace('/login?expired')
    }

    async function validate(renew = false) {
      if (pending || signal.aborted) return
      window.clearTimeout(retry)
      pending = true
      let awaitingResponse = true
      try {
        const response = await fetch(renew ? endpoint + '/activity' : endpoint, {
          method: renew ? 'POST' : 'GET',
          headers: renew && current ? { 'X-CSRF-Token': current.csrf } : {},
          signal: AbortSignal.any([signal, AbortSignal.timeout(10000)]),
        })
        awaitingResponse = false
        if (signal.aborted) return
        if (response.status === 401) {
          revoke()
          return
        }
        if (response.status === 403) {
          lifetime.abort()
          setSession(undefined)
          setFailure('denied')
          return
        }
        if (!response.ok) throw new Error()
        const next: Session = await response.json()
        if (signal.aborted) return
        if (!next.user || !next.csrf || !Number.isFinite(next.remainingMs) || next.remainingMs <= 0) throw new Error()
        if (suspended && Date.now() >= deadline) {
          revoke()
          return
        }
        if (current && (current.csrf !== next.csrf || current.user !== next.user)) {
          lifetime.abort()
          setSession(undefined)
          location.reload()
          return
        }
        if (!layout) {
          setLayoutIssue(undefined)
          layout = await loadLayout(apps, next.csrf, signal, setLayoutIssue, revoke)
        }
        if (signal.aborted) return
        current = next
        if (recheck) return
        suspended = false
        setReconnecting(false)
        setSession({ ...next, layout })
        window.clearTimeout(timeout)
        deadline = Date.now() + next.remainingMs
        timeout = window.setTimeout(() => {
          if (suspended) {
            revoke()
            return
          }
          setSession(undefined)
          layout = undefined
          void validate()
        }, next.remainingMs)
      } catch (error) {
        if (signal.aborted) return
        // Only a failed transport can suspend an already validated desktop.
        // Keep the original deadline. Retry with a read, never an activity POST.
        if (awaitingResponse && current && layout && deadline > 0 &&
            (error instanceof TypeError || error instanceof DOMException && error.name === 'TimeoutError')) {
          suspended = true
          setReconnecting(true)
          retry = window.setTimeout(check, 1500)
          return
        }
        lifetime.abort()
        setSession(undefined)
        setFailure('unavailable')
      } finally {
        pending = false
        if (recheck) {
          recheck = false
          void validate()
        }
      }
    }

    // Only recent user input can extend the idle deadline. Focus and expiry
    // checks are reads, including when a second tab has renewed the session.
    function activity() {
      if (suspended || !current || pending || performance.now() - lastActivity < 60000) return
      lastActivity = performance.now()
      void validate(true)
    }
    const check = () => { void validate() }
    // The app search shortcut listens on document, outside the inert subtree.
    window.addEventListener('keydown', event => {
      if (suspended) event.stopImmediatePropagation()
    }, { capture: true, signal })
    window.addEventListener('online', () => { if (suspended) check() }, { signal })
    window.addEventListener('keydown', activity, { signal })
    window.addEventListener('pointerdown', activity, { signal })
    window.addEventListener('focus', check, { signal })
    // A suspended tab may miss the broadcast. Keep its old pixels covered
    // until a read started after it became visible has succeeded.
    document.addEventListener('visibilitychange', () => {
      if (document.hidden) document.body.style.visibility = 'hidden'
      else if (pending) recheck = true
      else check()
    }, { signal })
    function hidePage() {
      document.body.hidden = true
      lifetime.abort()
      setSession(undefined)
    }
    function restorePage(event: PageTransitionEvent) {
      if (event.persisted) location.reload()
    }
    window.addEventListener('pagehide', hidePage)
    window.addEventListener('pageshow', restorePage)
    signal.addEventListener('abort', () => {
      window.clearTimeout(timeout)
      window.clearTimeout(retry)
    })
    if (document.hidden) document.body.style.visibility = 'hidden'
    check()
    return () => {
      lifetime.abort()
      window.clearTimeout(lockTimeout)
      window.removeEventListener('pagehide', hidePage)
      window.removeEventListener('pageshow', restorePage)
      document.body.style.visibility = ''
      tabs.close()
    }
  }, [apps])

  async function leave(action: 'lock' | 'signOut') {
    if (!session) return
    setLeaving(true)
    setFailure(undefined)
    // Lock takes priority over an outstanding save. A delayed or failed
    // write must never keep the session accessible.
    if (action === 'lock') channel.current?.postMessage('locking')
    else await session.layout.flush()
    controller.current?.abort()
    try {
      await leaveDesktop(action, session.csrf, channel.current)
      setSession(undefined)
    } catch {
      if (action === 'lock') channel.current?.postMessage('lock-failed')
      setFailure(action === 'lock' ? 'lockFailed' : 'signOutFailed')
    }
  }

  const lock = () => leave('lock')
  const signOut = () => leave('signOut')
  if (failure) return <SignIn key={failure} issue={failure}
    retry={failure === 'signOutFailed' ? signOut : failure === 'lockFailed' && session ? lock : undefined} />
  if (!session || leaving) return null
  const language = sessionStorage.getItem('language') ?? 'en'
  return <>
    {reconnecting && <div role="status" style={{ visibility: 'visible', position: 'fixed', inset: 0, display: 'grid', placeItems: 'center' }}>
      RunMyBox · {messages.get(language).opening}
    </div>}
    <div inert={reconnecting} aria-hidden={reconnecting || undefined}>
      <SessionToken value={session.csrf}>
        <SessionUser value={session.user}>
          <SessionLock value={lock}>
            <Preview key={session.user} apps={apps} layout={session.layout} layoutIssue={layoutIssue}
              initialLanguage={language}
              account={{ user: session.user, signOut }} />
          </SessionLock>
        </SessionUser>
      </SessionToken>
    </div>
  </>
}
