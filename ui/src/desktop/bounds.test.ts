import { expect, it } from 'vitest'
import { edges, fit, place, resize, snapAt } from './bounds'

const area = { width: 901, height: 600 }
const box = { left: 100, top: 150, width: 400, height: 300 }

it('retains the original bounds through a smaller viewport', () => {
  expect(fit(box, { width: 275, height: 169 })).toEqual({ left: 0, top: 0, width: 275, height: 169 })
  expect(place('normal', area, box)).toEqual(box)
})

it.each(edges)('limits %s resizing to the desktop and keeps the opposite edge fixed', edge => {
  for (const delta of [-3000, 3000]) {
    const next = resize(box, edge, delta, delta, area)
    expect(fit(next, area)).toEqual(next)
    expect(edge.includes('w') ? next.left + next.width : next.left).toBe(edge.includes('w') ? 500 : 100)
    expect(edge.includes('n') ? next.top + next.height : next.top).toBe(edge.includes('n') ? 450 : 150)
  }
})

it('tiles odd widths without gaps, leaves the taskbar out and avoids unusably narrow halves', () => {
  const left = place(snapAt(0, 30, area), area, box)
  const right = place(snapAt(900, 30, area), area, box)
  expect(left.width).toBe(right.left)
  expect(left.width + right.width).toBe(area.width)
  expect(place(snapAt(400, 0, area), area, box)).toEqual({ ...area, left: 0, top: 0 })
  expect(snapAt(0, 30, { ...area, width: 375 })).toBe('normal')
})
