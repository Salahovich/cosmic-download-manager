import { expect, test } from 'vitest'
import type { Download, Group, Status } from '../backend/types'
import { linesOf, PAGE_SIZE, pageOf, pagesOf, type SectionName, totalOf } from './lines'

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
const ALL_OPEN: ReadonlySet<SectionName> = new Set()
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
    closed: ALL_OPEN,
    open: false,
  })
  expect(ids(lines)).toEqual([
    'section-unfinished',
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
    closed: ALL_OPEN,
  }
  expect(ids(linesOf({ ...parts, open: false }))).toEqual(['section-unfinished', 'group-g'])
  expect(ids(linesOf({ ...parts, open: true }))).toEqual(['section-unfinished', 'group-g', 'a'])
})

test('a group in which everything failed is still there', () => {
  const lines = linesOf({
    unfinished: [],
    failed: [make('a', 'failed', 'g')],
    finished: [],
    groups: [group('g')],
    closed: ALL_OPEN,
    open: false,
  })
  expect(ids(lines)).toEqual(['section-unfinished', 'group-g', 'a'])
})

test('a closed section keeps its heading and its number, but not from a search', () => {
  const parts = {
    unfinished: [make('a', 'active')],
    failed: [make('b', 'failed')],
    finished: [make('c', 'finished'), make('d', 'finished')],
    groups: [],
    closed: new Set<SectionName>(['unfinished', 'finished']),
  }
  const lines = linesOf({ ...parts, open: false })
  expect(ids(lines)).toEqual(['section-unfinished', 'section-failed', 'b', 'section-finished'])
  expect(lines.at(-1)).toMatchObject({ count: 2, open: false })
  expect(linesOf({ ...parts, open: true })).toHaveLength(7)
})

test('a list of one kind has no headings', () => {
  const lines = linesOf({
    unfinished: [],
    failed: [],
    finished: [make('a', 'finished')],
    groups: [],
    open: false,
  })
  expect(ids(lines)).toEqual(['a'])
})

test('pages cover everything once, and repeat the heading they begin under', () => {
  const finished = Array.from({ length: PAGE_SIZE * 2 }, (_, index) => make(`f${index}`, 'finished'))
  const lines = linesOf({ unfinished: [], failed: [], finished, groups: [], closed: ALL_OPEN, open: false })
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
    make('b', 'active', 'g', { size: 300, received: 100, speed: 5 }),
  ])
  expect(total).toMatchObject({
    files: 2,
    finished: 1,
    active: 1,
    progress: 0.5,
    speed: 5,
    size: 400,
  })
  const unknown = totalOf([make('a', 'finished'), make('b', 'queued')])
  expect(unknown).toMatchObject({ progress: 0.5, size: undefined })
})
