import { useCallback, useLayoutEffect, useState } from 'react'
import type { LayoutIssue } from '../session/layout'

// Keep only known desktop events. No transfer data, app state or response text.
export type NoticeKind = 'externalDrop' | 'incompatible' | LayoutIssue

interface NotificationState {
  open: boolean
  notice?: NoticeKind
  entries: { kind: NoticeKind, time: Date, unread: boolean }[]
}

export function useNotifications(layoutIssue?: LayoutIssue) {
  const [{ open, notice, entries }, update] = useState<NotificationState>({ open: false, entries: [] })

  const setNotice = useCallback((kind?: NoticeKind) => {
    const time = new Date()
    update(state => {
      // Hiding the transient alert leaves its message available for review.
      if (!kind) return { ...state, notice: undefined }
      const entry = { kind, time, unread: !state.open }
      return {
        open: state.open,
        notice: state.open ? undefined : kind,
        entries: [entry, ...state.entries.filter(item => item.kind !== kind)],
      }
    })
  }, [])

  useLayoutEffect(() => {
    if (layoutIssue) setNotice(layoutIssue)
  }, [layoutIssue, setNotice])

  const setOpen = useCallback((open: boolean) => {
    update(state => open
      ? { open, entries: state.entries.map(item => ({ ...item, unread: false })) }
      : { ...state, open })
  }, [])

  function dismiss(kind: NoticeKind) {
    update(state => ({ ...state, entries: state.entries.filter(item => item.kind !== kind) }))
  }

  return { notice, setNotice, center: { open, setOpen, entries, dismiss } }
}
