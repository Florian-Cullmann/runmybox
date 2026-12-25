import { useCallback, useLayoutEffect, useRef, useState } from 'react'
import type { LayoutIssue } from '../session/layout'
import { healthGuidance, resourceName, type HealthNotice, type HealthView } from './health'
import { messages } from './messages'

// Keep only known desktop events. No transfer data, app state or response text.
type LocalNotice = 'externalDrop' | 'incompatible' | LayoutIssue
export type NoticeKind = LocalNotice | HealthNotice

export function noticeText(language: string, kind: NoticeKind) {
  const t = messages.get(language)
  if (typeof kind === 'string') {
    const icon = kind === 'externalDrop' ? 'fileUpload' : kind === 'incompatible' ? 'openSelection' : 'desktopLayout'
    return { icon, subject: t[icon], body: t[kind], banner: t[kind] } as const
  }
  const status = kind.level === 'recovered' ? t.healthRecovered :
    kind.level === 'warning' ? t.healthWarning : t.healthCritical
  const subject = [kind.source === 'simulation' && t.simulated, resourceName(language, kind)].filter(Boolean).join(' · ')
  const body = kind.level === 'recovered' ? status : status + ' · ' + healthGuidance(language, kind)
  return { icon: 'health', subject, body, banner: subject + ' · ' + body } as const
}

interface NotificationState {
  open: boolean
  notice?: NoticeKind
  entries: { kind: NoticeKind, time: Date, unread: boolean }[]
}

export function useNotifications(layoutIssue?: LayoutIssue, health?: HealthView) {
  const [{ open, notice, entries }, update] = useState<NotificationState>({ open: false, entries: [] })
  const previous = useRef<HealthView | undefined>(undefined)

  const setNotice = useCallback((kind?: LocalNotice) => {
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

  useLayoutEffect(() => {
    const before = previous.current
    previous.current = health
    if (!before && !health) return
    // A dismissed incident stays dismissed until a transition. Acknowledging
    // it removes the warning here but leaves the fault visible in Settings.
    const changed = health?.checks.filter((check, i) => check.id && !check.acknowledged &&
      check.id !== before?.checks[i].id && (check.level !== 'recovered' || before?.checks[i].id)) ?? []
    const incoming = changed.map(check => ({
      kind: { source: health!.source, resource: check.resource, level: check.level }, time: new Date(check.changed!),
    }))
    function keep(kind: NoticeKind) {
      return typeof kind === 'string' || (health?.checks.some(check => check.resource === kind.resource &&
        check.level === kind.level && !check.acknowledged) && !changed.some(check => check.resource === kind.resource))
    }
    update(state => ({
      open: state.open,
      notice: state.open ? undefined : incoming[0]?.kind ?? (state.notice && keep(state.notice) ? state.notice : undefined),
      entries: [...incoming.map(item => ({ ...item, unread: !state.open })), ...state.entries.filter(item => keep(item.kind))],
    }))
  }, [health])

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
