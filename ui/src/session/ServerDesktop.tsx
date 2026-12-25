import { useEffect, useRef, useState } from 'react'
import { Preview } from '../Preview'
import type { RegisteredApp } from '../desktop/registry'
import { SessionToken, SessionUser } from '../desktop/SessionToken'
import { loadLayout, type LayoutIssue, type LayoutSession } from './layout'
import { SignIn } from './SignIn'

const endpoint = '/api/v1/session'
interface Session { user: string, csrf: string, remainingMs: number }

export function ServerDesktop({ apps }: { apps: readonly RegisteredApp[] }) {
  if (location.pathname === '/login') {
    const token = document.querySelector<HTMLMetaElement>('meta[name=runmybox-login]')?.content
    return <SignIn token={token} issue={!token ? 'unavailable'
      : new URLSearchParams(location.search).has('expired') ? 'expired' : undefined} />
  }
  return <AuthenticatedDesktop apps={apps} />
}

export function AuthenticatedDesktop({ apps }: { apps: readonly RegisteredApp[] }) {
  const [session, setSession] = useState<Session & { layout: LayoutSession }>()
  const [layoutIssue, setLayoutIssue] = useState<LayoutIssue>()
  const [failure, setFailure] = useState<'unavailable' | 'denied' | 'signOutFailed'>()
  const [signingOut, setSigningOut] = useState(false)
  const controller = useRef<AbortController | null>(null)
  const channel = useRef<BroadcastChannel | null>(null)

  useEffect(() => {
    const lifetime = new AbortController()
    controller.current = lifetime
    const tabs = new BroadcastChannel('runmybox-session')
    channel.current = tabs
    tabs.onmessage = event => {
      if (event.data !== 'signed-out' && event.data !== 'signed-in') return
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
        setSession({ ...next, layout })
        window.clearTimeout(timeout)
        timeout = window.setTimeout(() => {
          setSession(undefined)
          layout = undefined
          void validate()
        }, next.remainingMs)
      } catch {
        if (!signal.aborted) setFailure('unavailable')
      } finally {
        pending = false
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
    window.addEventListener('pageshow', event => { if (event.persisted) location.reload() }, { signal })
    window.addEventListener('pagehide', () => { document.body.hidden = true }, { signal })
    signal.addEventListener('abort', () => window.clearTimeout(timeout))
    check()
    return () => {
      lifetime.abort()
      tabs.close()
    }
  }, [apps])

  async function signOut() {
    if (!session) return
    setSigningOut(true)
    await session.layout.flush()
    controller.current?.abort()
    try {
      const result = await fetch(endpoint, {
        method: 'DELETE', headers: { 'X-CSRF-Token': session.csrf }, signal: AbortSignal.timeout(10000),
      })
      if (result.status === 403) {
        // A different tab may have replaced the session. Never replay a
        // logout against the new session without fresh confirmation.
        location.reload()
        return
      }
      if (!result.ok && result.status !== 401) throw new Error()
      channel.current?.postMessage('signed-out')
      setSession(undefined)
      location.replace('/login')
    } catch {
      setFailure('signOutFailed')
    }
  }

  if (failure) return <SignIn key={failure} issue={failure} retry={failure === 'signOutFailed' ? signOut : undefined} />
  if (!session || signingOut) return null
  return (
    <SessionToken value={session.csrf}>
      <SessionUser value={session.user}>
        <Preview key={session.user} apps={apps} layout={session.layout} layoutIssue={layoutIssue}
          initialLanguage={sessionStorage.getItem('language') ?? 'en'}
          account={{ user: session.user, signOut }} />
      </SessionUser>
    </SessionToken>
  )
}
