import { expect, test } from 'vitest'
import type { Download } from './backend/types'
import {
  atClock,
  dayAfter,
  daysAhead,
  formatSoon,
  isInLine,
  isSnoozed,
  nextHalfHour,
  suggestTimes,
  toClock,
} from './waiting'

const at = (day: number, hours: number, minutes = 0): number =>
  new Date(2026, 11, day, hours, minutes).getTime()
const download = (status: Download['status'], startAt?: number): Download => ({ status, startAt }) as Download

test('is snoozed only until its time has come', () => {
  expect(isSnoozed(download('queued', 200), 100)).toBe(true)
  expect(isSnoozed(download('queued', 200), 200)).toBe(false)
  expect(isSnoozed(download('queued'), 100)).toBe(false)
  expect(isSnoozed(download('paused', 200), 100)).toBe(false)
  expect(
    [download('active'), download('queued'), download('queued', 200), download('paused')].map(isInLine),
  ).toEqual([true, true, true, false])
  expect(isInLine(download('queued', Date.now() + 60_000))).toBe(false)
})

test('names the days that are near', () => {
  const now = at(29, 22, 15)
  expect(formatSoon(at(29, 23), now)).toMatch(/^Today, /)
  expect(formatSoon(at(30, 2), now)).toMatch(/^Tomorrow, /)
  expect(formatSoon(at(33, 8), now)).toMatch(/^Saturday, /)
  expect(formatSoon(at(40, 8), now)).not.toMatch(/day, /)
})

test('suggests tonight only while it is not night yet', () => {
  expect(suggestTimes(at(29, 15)).map(({ name }) => name)).toContain('Tonight')
  expect(suggestTimes(at(29, 21, 30)).map(({ name }) => name)).not.toContain('Tonight')
  for (const now of [at(29, 15), at(29, 23, 59)]) {
    expect(suggestTimes(now).every((time) => time.at > now)).toBe(true)
    expect(suggestTimes(now).at(-1)!.at).toBe(dayAfter(now, 1) + 8 * 3_600_000)
  }
})

test('puts a clock time on a day', () => {
  const days = daysAhead(at(29, 22, 15))
  expect(days.slice(0, 2).map(({ name }) => name)).toEqual(['Today', 'Tomorrow'])
  expect(new Set(days.map(({ name }) => name)).size).toBe(14)
  expect(atClock(days[2]!.value, '06:05')).toBe(at(31, 6, 5))
  expect(atClock(days[0]!.value, '')).toBeUndefined()
  expect(toClock(at(31, 6, 5))).toBe('06:05')
  expect(nextHalfHour(at(29, 22, 15))).toBe(at(29, 23))
  expect(nextHalfHour(at(29, 22, 0))).toBe(at(29, 22, 30))
})
