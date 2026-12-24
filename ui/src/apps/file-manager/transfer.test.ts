import { expect, it } from 'vitest'
import { sample } from './sample'
import { apply, payload } from './transfer'

it('copies a selection atomically, rejects conflicts and keeps both originals intact', () => {
  const pair = payload(sample.children('docs'), 'copy')
  expect(apply(sample, pair, 'inbox')).toBe('conflict')
  expect(sample.children('inbox')).toHaveLength(1)
  const copied = apply(sample, pair, 'empty')
  if (typeof copied === 'string') throw Error(copied)
  expect(copied.children('empty').map(item => item.text)).toEqual(sample.children('docs').map(item => item.text))
  expect(copied.children('docs')).toEqual(sample.children('docs'))
  expect(copied.children('empty')[0].id).not.toBe(sample.children('docs')[0].id)
})

it('rejects denied, cyclic and stale moves and keeps folder children attached', () => {
  const selection = payload([sample.get('photos')], 'move')
  expect(apply(sample, selection, 'restricted')).toBe('blocked')
  expect(apply(sample, selection, 'photos')).toBe('blocked')
  const moved = apply(sample, selection, 'empty')
  if (typeof moved === 'string') throw Error(moved)
  expect(moved.path('photos').map(entry => entry.id)).toEqual(['home', 'empty', 'photos'])
  expect(moved.children('photos')).toEqual(sample.children('photos'))
  expect(apply(moved, selection, 'team')).toBe('blocked')
})
