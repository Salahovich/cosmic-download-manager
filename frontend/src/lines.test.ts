import { expect, test } from 'vitest'
import type { Download, Group, Status } from './backend/types'
import { linesOf, PAGE_SIZE, pageOf, pagesOf, totalOf } from './lines'

const make = (id: string, status: Status, group?: string, more: Partial<Download> = {}): Download => ({
  id,
  url: `https://example.com/${id}`,
  name: id,
  kind: 'other',
  folder: '',
  status,
  received: 0,
  speed: 0,
  parts: [],
  connections: 0,
  speedLimit: null,
  seconds: 0,
  peakSpeed: 0,
  resumable: true,
  addedAt: 0,
  group,
  ...more,
})
const group = (id: string, collapsed = false): Group => ({ id, name: id, collapsed })
const ids = (lines: { id: string }[]): string[] => lines.map(({ id }) => id)

test('a group stands where its first download is, and finished ones leave it', () => {
  const lines = linesOf({
    unfinished: [
      make('a', 'active'),
      make('b', 'queued', 'g'),
      make('c', 'queued'),
      make('d', 'paused', 'g'),
    ],
    failed: [make('e', 'failed', 'g'), make('f', 'failed')],
    finished: [make('h', 'finished', 'g')],
    groups: [group('g')],
    open: false,
  })
  expect(ids(lines)).toEqual([
    'a',
    'group-g',
    'b',
    'd',
    'e',
    'c',
    'section-failed',
    'f',
    'section-finished',
    'h',
  ])
})

test('a collapsed group hides its downloads, but not from a search', () => {
  const parts = {
    unfinished: [make('a', 'queued', 'g')],
    failed: [],
    finished: [],
    groups: [group('g', true)],
  }
  expect(ids(linesOf({ ...parts, open: false }))).toEqual(['group-g'])
  expect(ids(linesOf({ ...parts, open: true }))).toEqual(['group-g', 'a'])
})

test('a group in which everything failed is still there', () => {
  const lines = linesOf({
    unfinished: [],
    failed: [make('a', 'failed', 'g')],
    finished: [],
    groups: [group('g')],
    open: false,
  })
  expect(ids(lines)).toEqual(['group-g', 'a'])
})

test('pages cover everything once, and repeat the heading they begin under', () => {
  const finished = Array.from({ length: PAGE_SIZE * 2 }, (_, index) => make(`f${index}`, 'finished'))
  const lines = linesOf({ unfinished: [], failed: [], finished, groups: [], open: false })
  expect(pagesOf(lines)).toBe(3)
  const pages = [0, 1, 2].map((page) => pageOf(lines, page))
  expect(pages.map((page) => page[0]!.id)).toEqual([
    'section-finished',
    'section-finished',
    'section-finished',
  ])
  expect(pages.flatMap((page) => ids(page).slice(1))).toEqual(ids(finished))
})

test('a group adds up, also while some sizes are unknown', () => {
  const total = totalOf([
    make('a', 'finished', 'g', { size: 100, received: 100 }),
    make('b', 'active', 'g', { size: 300, received: 100, speed: 5, peakSpeed: 9 }),
  ])
  expect(total).toMatchObject({
    files: 2,
    finished: 1,
    active: 1,
    progress: 0.5,
    speed: 5,
    peak: 9,
    size: 400,
  })
  const unknown = totalOf([make('a', 'finished'), make('b', 'queued')])
  expect(unknown).toMatchObject({ progress: 0.5, size: undefined })
})
