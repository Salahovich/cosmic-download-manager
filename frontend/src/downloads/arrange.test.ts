import { expect, test } from 'vitest'
import { countFilters, NO_FILTERS, passes, sorted } from './arrange'
import type { Download } from '../backend/types'

const MB = 1024 * 1024
const NOW = 1_800_000_000_000

const download = (name: string, rest: Partial<Download> = {}): Download => ({
  id: name,
  url: 'https://example.com/f',
  name,
  kind: 'other',
  folder: '',
  status: 'queued',
  received: 0,
  speed: 0,
  parts: [],
  connections: 0,
  speedLimit: null,
  seconds: 0,
  peakSpeed: 0,
  resumable: true,
  addedAt: NOW,
  ...rest,
})
const names = (downloads: Download[]): string => downloads.map(({ name }) => name).join(' ')

test('default order is the queue, and the latest finished first', () => {
  const queue = [download('b', { addedAt: 2 }), download('a', { addedAt: 1 })]
  expect(names(sorted(queue, { key: 'default', descending: false }))).toBe('a b')
  const done = [download('old', { finishedAt: 5 }), download('new', { finishedAt: 9 })]
  expect(names(sorted(done, { key: 'default', descending: false }))).toBe('new old')
})

test('sorts names the way people count', () => {
  const list = [download('part 10'), download('Part 2'), download('part 1')]
  expect(names(sorted(list, { key: 'name', descending: false }))).toBe('part 1 Part 2 part 10')
})

test('sorting by speed uses the past speed of finished downloads', () => {
  const list = [
    download('slow', { received: 10, seconds: 10 }),
    download('running', { speed: 5 }),
    download('fast', { received: 100, seconds: 10 }),
  ]
  expect(names(sorted(list, { key: 'speed', descending: true }))).toBe('fast running slow')
})

test('filters combine, and choices inside one filter add up', () => {
  const clip = download('clip', { url: 'https://youtu.be/1', kind: 'video', size: 50 * MB })
  expect(passes(clip, { ...NO_FILTERS, sites: ['YouTube', 'X'] }, NOW)).toBe(true)
  expect(passes(clip, { ...NO_FILTERS, sites: ['X'] }, NOW)).toBe(false)
  expect(passes(clip, { ...NO_FILTERS, sites: ['YouTube'], kinds: ['audio'] }, NOW)).toBe(false)
  expect(passes(clip, { ...NO_FILTERS, size: 'small' }, NOW)).toBe(true)
  expect(passes(download('unknown'), { ...NO_FILTERS, size: 'small' }, NOW)).toBe(false)
  expect(passes({ ...clip, addedAt: NOW - 2 * 86_400_000 }, { ...NO_FILTERS, age: 'day' }, NOW)).toBe(false)
  expect(countFilters({ ...NO_FILTERS, sites: ['X', 'YouTube'], age: 'day' })).toBe(2)
})
