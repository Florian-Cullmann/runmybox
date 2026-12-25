import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Preview } from '../Preview'
import type { RegisteredApp } from '../desktop/registry'
import { SessionLock, SessionToken, SessionUser } from '../desktop/SessionToken'
import { channelName, endpoint, leaveDesktop } from './access'
import { loadLayout, type LayoutIssue, type LayoutSession } from './layout'
import { SignIn } from './SignIn'

interface Session { user: string, csrf: string, remainingMs: number }

export function ServerDesktop({ apps }: { apps: readonly RegisteredApp[] }) {
  if (location.pathname === '/login') {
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
  const controller = useRef<AbortController | null>(null)
  const channel = useRef<BroadcastChannel | null>(null)

  useLayoutEffect(() => {
    if (failure || (session && !document.hidden)) document.body.style.visibility = ''
  }, [session, failure])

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
      pending = true
      try {
        const response = await fetch(renew ? endpoint + '/activity' : endpoint, {
          method: renew ? 'POST' : 'GET',
          headers: renew && current ? { 'X-CSRF-Token': current.csrf } : {},
          signal: AbortSignal.any([signal, AbortSignal.timeout(10000)]),
        })
        if (signal.aborted) return
        if (response.status === 401) {
          revoke()
          return
        }
        if (response.status === 403) {
          lifetime.abort()
          setFailure('denied')
          return
        }
        if (!response.ok) throw new Error()
        const next: Session = await response.json()
        if (signal.aborted) return
        if (!next.user || !next.csrf || !(next.remainingMs > 0)) throw new Error()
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
        setSession({ ...next, layout })
        window.clearTimeout(timeout)
        timeout = window.setTimeout(() => {
          setSession(undefined)
          layout = undefined
          void validate()
        }, next.remainingMs)
      } catch {
        if (!signal.aborted) {
          lifetime.abort()
          setFailure('unavailable')
        }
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
      if (!current || pending || performance.now() - lastActivity < 60000) return
      lastActivity = performance.now()
      void validate(true)
    }
    const check = () => { void validate() }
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
    }
    function restorePage(event: PageTransitionEvent) {
      if (event.persisted) location.reload()
    }
    window.addEventListener('pagehide', hidePage)
    window.addEventListener('pageshow', restorePage)
    signal.addEventListener('abort', () => window.clearTimeout(timeout))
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
  return (
    <SessionToken value={session.csrf}>
      <SessionUser value={session.user}>
        <SessionLock value={lock}>
          <Preview key={session.user} apps={apps} layout={session.layout} layoutIssue={layoutIssue}
            initialLanguage={sessionStorage.getItem('language') ?? 'en'}
            account={{ user: session.user, signOut }} />
        </SessionLock>
      </SessionUser>
    </SessionToken>
  )
}
