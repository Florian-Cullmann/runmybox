export interface Size { width: number, height: number }
export interface Bounds extends Size { left: number, top: number }
export type Mode = 'normal' | 'left' | 'right' | 'maximized'
export const edges = ['n', 'e', 's', 'w', 'nw', 'ne', 'sw', 'se'] as const
export type Edge = typeof edges[number]

const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n))

export function fit(box: Bounds, area: Size): Bounds {
  const width = clamp(box.width, 286, area.width)
  const height = clamp(box.height, 188, area.height)
  return {
    width, height,
    left: clamp(box.left, 0, area.width - width),
    top: clamp(box.top, 0, area.height - height),
  }
}

export function place(mode: Mode, area: Size, normal: Bounds): Bounds {
  if (mode === 'normal') return fit(normal, area)
  if (mode === 'maximized') return { ...area, left: 0, top: 0 }
  const half = Math.floor(area.width / 2)
  const left = mode === 'left' ? 0 : half
  return { left, top: 0, width: left ? area.width - half : half, height: area.height }
}

export function resize(box: Bounds, edge: Edge, dx: number, dy: number, area: Size): Bounds {
  const right = box.left + box.width
  const bottom = box.top + box.height
  const left = edge.includes('w') ? clamp(box.left + dx, 0, Math.max(0, right - 286)) : box.left
  const top = edge.includes('n') ? clamp(box.top + dy, 0, Math.max(0, bottom - 188)) : box.top
  const width = edge.includes('e') ? box.width + dx : right - left
  const height = edge.includes('s') ? box.height + dy : bottom - top
  return fit({ left, top, width: Math.min(width, area.width - left), height: Math.min(height, area.height - top) }, area)
}

export function snapAt(x: number, y: number, area: Size): Mode {
  if (y <= 12) return 'maximized'
  if (area.width >= 572 && x <= 12) return 'left'
  if (area.width >= 572 && x >= area.width - 12) return 'right'
  return 'normal'
}
