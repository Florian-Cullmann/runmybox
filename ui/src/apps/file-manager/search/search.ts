import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { problem, query, refreshFiles, request } from '../server'
import { location, type Catalog, type ContentFilter, type Pane } from '../workspace'

interface Match {
  id: string
  revision: string
}

interface Result {
  filter: ContentFilter
  catalog: Catalog
  ids?: Set<string>
}

function onVisibilityChange(refresh: () => void) {
  document.addEventListener('visibilitychange', refresh)
  return () => document.removeEventListener('visibilitychange', refresh)
}

function visible() { return !document.hidden }

// Keep one search per displayed pane. The filter object identifies this
// particular edit, even if the user types A, B and then A again.
export function useSearch(catalog: Catalog, pane: Pane | undefined, server?: { token: string, busy: boolean }) {
  const [result, setResult] = useState<Result>()
  const retried = useRef<ContentFilter>(undefined)
  const shown = useSyncExternalStore(onVisibilityChange, visible)
  const filter = pane?.content
  const root = pane && catalog.get(location(pane))
  const token = server && !server.busy && shown ? server.token : undefined

  useEffect(() => {
    setResult(undefined)
    if (!token || !filter?.term.trim() || !root?.server || root.problem) return
    const { share, folder } = root.server
    const controller = new AbortController()
    const { signal } = controller
    const run = { filter, catalog }
    const current = ({ id, revision }: Match) => {
      const item = catalog.get(id)
      return item?.parent === root.id && item.server?.revision === revision
    }
    const invalidate = () => {
      setResult(run)
      // One automatic retry against a fresh listing. A persistent mismatch
      // must not start a refresh loop or expose a partial result.
      if (retried.current !== filter) {
        retried.current = filter
        refreshFiles()
      }
    }
    const fail = (error: unknown) => {
      if (signal.aborted) return
      if (['fileConflict', 'missing', 'forbidden'].includes(problem(error))) invalidate()
      else setResult(run)
    }

    // Only recheck this directory's metadata while results are visible.
    // Unchanged folders need no repeated content scans or preview reads.
    const recheck = async () => {
      try {
        const path = 'shares/' + encodeURIComponent(share) + '/entries' + query(folder)
        const rows: Match[] = await (await request(path, token, signal)).json()
        if (signal.aborted) return
        if (rows.length !== catalog.children(root.id).length || !rows.every(current)) return invalidate()
        timer = window.setTimeout(recheck, 5000)
      } catch (error) { fail(error) }
    }
    const search = async () => {
      try {
        const body = { share, folder, query: filter.term.trim(), format: filter.format }
        const matches: Match[] = await (await request('files/search', token, signal, body)).json()
        if (signal.aborted) return
        if (!matches.every(current)) return invalidate()
        retried.current = undefined
        setResult({ ...run, ids: new Set(matches.map(item => item.id)) })
        timer = window.setTimeout(recheck, 5000)
      } catch (error) { fail(error) }
    }
    let timer = window.setTimeout(search, 250)
    return () => {
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [catalog, root, filter, token])

  if (!filter) return
  if (!filter.term.trim()) return { message: 'prompt' } as const
  if (!token || result?.catalog !== catalog || result.filter !== filter) return { message: 'searching' } as const
  return result.ids ? { ids: result.ids } : { message: 'failed' } as const
}
