export const endpoint = '/api/v1/session'
export const channelName = 'runmybox-session'

export async function leaveDesktop(action: 'lock' | 'signOut', csrf: string, tabs: BroadcastChannel | null) {
  const lock = action === 'lock'
  const result = await fetch(lock ? endpoint + '/lock' : endpoint, {
    method: lock ? 'POST' : 'DELETE', headers: { 'X-CSRF-Token': csrf },
    signal: AbortSignal.timeout(10000), keepalive: true,
  })
  if (result.status === 403 && !lock) {
    // A replacement session needs fresh confirmation before sign-out.
    location.reload()
    return
  }
  if (!result.ok && result.status !== 401) throw new Error()
  tabs?.postMessage(lock ? 'locked' : 'signed-out')
  location.replace('/login')
}
