import type { Bounds, Size } from './bounds'
import type { ShortcutPosition } from './preferences'

const gap = 6
const inset = 4

type Point = Pick<Bounds, 'left' | 'top'>

// A closest free position is either the requested coordinate or flush with
// a boundary on each axis. Check those edges instead of snapping to a grid.
function nearest(area: Size, desired: Bounds, occupied: Bounds[], directionFrom?: Point) {
  const { width, height } = desired
  const x = (n: number) => Math.max(inset, Math.min(Math.round(n), area.width - width - inset))
  const y = (n: number) => Math.max(inset, Math.min(Math.round(n), area.height - height - inset))
  const xs = new Set([x(desired.left)])
  const ys = new Set([y(desired.top)])
  for (const box of occupied) {
    xs.add(x(Math.floor(box.left) - width - gap)).add(x(Math.ceil(box.left + box.width) + gap))
    ys.add(y(Math.floor(box.top) - height - gap)).add(y(Math.ceil(box.top + box.height) + gap))
  }
  let best: Bounds | undefined
  let distance = Infinity
  for (const left of xs) {
    for (const top of ys) {
      // Arrow keys skip a blocking shortcut without changing the other axis.
      if (directionFrom && (
        Math.sign(left - directionFrom.left) !== Math.sign(desired.left - directionFrom.left) ||
        Math.sign(top - directionFrom.top) !== Math.sign(desired.top - directionFrom.top)
      )) continue
      const d = (left - desired.left) ** 2 + (top - desired.top) ** 2
      if (d >= distance || occupied.some(box =>
        left < box.left + box.width + gap && left + width + gap > box.left &&
        top < box.top + box.height + gap && top + height + gap > box.top)) continue
      best = { left, top, width, height }
      distance = d
      if (!d) return best
    }
  }
  return best
}

export function shortcutLayout(ids: string[], area: Size, saved: ShortcutPosition[] = [], reserved?: Bounds) {
  const compact = area.width <= 800 || area.height < 440
  const width = compact ? 90 : 96
  const height = compact ? 68 : 76
  const start = compact ? 12 : 20
  const rows = Math.max(1, Math.floor((area.height - start - inset + gap) / (height + gap)))
  const occupied = reserved ? [reserved] : []
  const boxes = new Map<string, Bounds>()
  function add(id: string, point: Point) {
    const target = { left: point.left, top: point.top, width, height }
    // A very small workspace can run out of free rectangles. Keep every
    // launcher reachable by scrolling the shortcut layer above the taskbar.
    const box = nearest(area, target, occupied) ?? {
      left: inset, top: Math.max(...occupied.map(b => b.top + b.height)) + gap, width, height,
    }
    boxes.set(id, box)
    occupied.push(box)
  }
  for (const point of saved) {
    if (ids.includes(point.appId) && !boxes.has(point.appId)) add(point.appId, point)
  }
  ids.forEach((id, i) => {
    if (!boxes.has(id)) add(id, {
      left: (compact ? inset : 8) + Math.floor(i / rows) * (width + gap),
      top: start + (i % rows) * (height + gap),
    })
  })
  return boxes
}

export function moveShortcut(boxes: Map<string, Bounds>, id: string, area: Size, point: Point,
  keyboard: boolean, reserved?: Bounds) {
  const from = boxes.get(id)!
  const occupied = [...boxes.values()].filter(box => box !== from)
  if (reserved) occupied.push(reserved)
  return nearest(area, { ...from, ...point }, occupied, keyboard ? from : undefined) ?? from
}
