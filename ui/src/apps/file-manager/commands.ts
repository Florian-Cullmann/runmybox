import type { KeyboardEvent, MouseEvent } from 'react'
import type { Entry } from './workspace'

export function selection(rows: Entry[], selected: string[], item: Entry, anchor: string | undefined, event: MouseEvent) {
  const index = rows.findIndex(row => row.id === anchor)
  if (event.shiftKey && index >= 0) {
    const end = rows.indexOf(item)
    return rows.slice(Math.min(index, end), Math.max(index, end) + 1).map(row => row.id)
  }
  if (event.metaKey || event.ctrlKey) {
    return selected.includes(item.id) ? selected.filter(id => id !== item.id) : [...selected, item.id]
  }
  return [item.id]
}

export function command(event: KeyboardEvent) {
  if (event.altKey || event.nativeEvent.isComposing || event.shiftKey || (!event.ctrlKey && !event.metaKey)) return
  const key = event.key.toLowerCase()
  if (key === 'a' || key === 'x' || key === 'c' || key === 'v') return key
}
