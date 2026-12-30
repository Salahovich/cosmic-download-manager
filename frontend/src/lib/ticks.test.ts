import { expect, test } from 'vitest'
import { axisTicks } from './ticks'

const MB = 1024 ** 2
const labels = (max: number, suffix?: string): string[] => axisTicks(max, suffix).map(({ label }) => label)

test('uses round steps and one unit', () => {
  expect(labels(47 * MB, '/s')).toEqual(['0', '20 MB/s', '40 MB/s', '60 MB/s'])
  expect(labels(8 * 1024 * MB)).toEqual(['0', '2 GB', '4 GB', '6 GB', '8 GB'])
})

test('always reaches the largest value', () => {
  for (const max of [1, 900, 1000, 1023, 1024, 1025, 5000, 999 * MB, 1023 * MB, 1.01 * 1024 * MB, 7e13]) {
    const ticks = axisTicks(max)
    expect(ticks.at(-1)!.value).toBeGreaterThanOrEqual(max * 0.999)
    expect(ticks.length).toBeLessThanOrEqual(6)
    expect(ticks.length).toBeGreaterThanOrEqual(2)
  }
})

test('survives an empty chart', () => {
  expect(axisTicks(0).at(-1)!.value).toBeGreaterThan(0)
})
