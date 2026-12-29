import { expect, test } from 'vitest'
import { summarise } from './stats'
import type { FileRecord, HourRecord } from './types'

const NOW = new Date(2026, 5, 15, 12).getTime()
const at = (day: number, hour: number): number => new Date(2026, 5, day, hour).getTime()

const file = (
  name: string,
  day: number,
  size: number,
  seconds: number,
  url = 'https://a.com/f',
): FileRecord => ({
  name,
  url,
  kind: 'other',
  size,
  seconds,
  peakSpeed: size / seconds,
  finishedAt: at(day, 10),
})
const hour = (day: number, clock: number, bytes: number, seconds: number, peakSpeed: number): HourRecord => ({
  at: at(day, clock),
  bytes,
  seconds,
  peakSpeed,
})

test('finds the records among the days asked for', () => {
  const files = [file('old and huge', 1, 9999, 999), file('big', 14, 500, 10), file('slow', 15, 100, 50)]
  const stats = summarise(files, [], 7, NOW)
  expect(stats.files).toBe(2)
  expect(stats.largest?.name).toBe('big')
  expect(stats.longest?.name).toBe('slow')
  expect(stats.fastest?.name).toBe('big')
  expect(stats.averageSeconds).toBe(30)
})

test('average speed counts busy seconds only, and compares with the days before', () => {
  const hours = [hour(7, 9, 100, 10, 12), hour(14, 9, 300, 10, 40), hour(15, 21, 100, 10, 15)]
  const stats = summarise([], hours, 7, NOW)
  expect(stats.averageSpeed).toBe(20)
  expect(stats.earlierAverageSpeed).toBe(10)
  expect(stats.peak).toEqual({ speed: 40, at: at(14, 9) })
  expect(stats.hours[9]).toBe(30)
  expect(stats.hours[21]).toBe(10)
  expect(stats.hours[3]).toBeUndefined()
})

test('has one entry for each day, empty ones too, ending today', () => {
  const { days } = summarise([], [hour(14, 9, 300, 10, 40)], 3, NOW)
  expect(days.map((day) => [new Date(day.at).getDate(), day.bytes])).toEqual([
    [13, 0],
    [14, 300],
    [15, 0],
  ])
  expect(days[0]!.averageSpeed).toBeUndefined()
})

test('counts a website once, whatever server the file came from', () => {
  const files = [
    file('a', 15, 10, 1, 'https://www.youtube.com/watch?v=1'),
    file('b', 15, 10, 1, 'https://r1.googlevideo.com/x'),
    file('c', 15, 90, 1, 'https://b.com/c'),
  ]
  expect(summarise(files, [], 7, NOW).sites.map(({ files, bytes }) => [files, bytes])).toEqual([
    [2, 20],
    [1, 90],
  ])
})

test('survives having no history', () => {
  const stats = summarise([], [], 30, NOW)
  expect(stats).toMatchObject({ files: 0, bytes: 0, averageSpeed: 0, averageSeconds: 0, peak: undefined })
})
