import type { Bounds, Size } from '../bounds'

export type Position = Pick<Bounds, 'left' | 'top'>

// Keep the default shortcut rail and taskbar usable. Only explicit movement
// changes the stored position, so a temporary resize does not move the clock.
export function clockBounds(area: Size, position: Position): Bounds {
  const edge = 12
  const rail = 108
  const width = Math.min(244, Math.max(0, area.width - rail - edge))
  const height = Math.min(154, Math.max(0, area.height - 2 * edge))
  return {
    left: Math.max(rail, Math.min(area.width - width - edge, Math.round(position.left))),
    top: Math.max(edge, Math.min(area.height - height - edge, Math.round(position.top))),
    width, height,
  }
}

export function visibleClockBounds(area: Size, position: Position) {
  const box = clockBounds(area, position)
  return box.width >= 160 && box.height >= 95 ? box : undefined
}

export function initialClock(area: Size): Position {
  const { left, top } = clockBounds(area, { left: area.width - 268, top: 24 })
  return { left, top }
}
