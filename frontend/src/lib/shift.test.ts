import { expect, test } from 'vitest'
import type { Part } from '../backend/types'
import { averageSpeed, mergeDone, scaleOf, shiftOf } from './shift'

const part = (id: number, start: number, length: number, received: number, speed = 0): Part => ({
  id,
  start,
  length,
  received,
  speed,
})

test('the fastest connection is 1, the slowest is -1', () => {
  const scale = scaleOf([part(0, 0, 10, 5, 20), part(1, 10, 10, 5, 100), part(2, 20, 10, 5, 60)])
  expect(scale).toEqual({ slowest: 20, fastest: 100 })
  expect(shiftOf(100, scale)).toBe(1)
  expect(shiftOf(60, scale)).toBe(0)
  expect(shiftOf(20, scale)).toBe(-1)
})

test('the scale leaves out finished parts', () => {
  expect(scaleOf([part(0, 0, 10, 10, 0), part(1, 10, 10, 5, 40), part(2, 20, 10, 5, 80)]).slowest).toBe(40)
})

test('nearly equal connections stay near the middle', () => {
  const scale = scaleOf([part(0, 0, 10, 5, 99), part(1, 10, 10, 5, 101)])
  expect(Math.abs(shiftOf(99, scale))).toBeLessThan(0.2)
  expect(Math.abs(shiftOf(101, scale))).toBeLessThan(0.2)
})

test('connections without any speed yet have the middle colour', () => {
  expect(shiftOf(0, scaleOf([part(0, 0, 10, 0), part(1, 10, 10, 0)]))).toBe(0)
  expect(shiftOf(0, scaleOf([]))).toBe(0)
})

test('the average leaves out finished parts', () => {
  expect(averageSpeed([part(0, 0, 10, 10, 0), part(1, 10, 10, 5, 40)])).toBe(40)
})

test('joins finished neighbours and nothing else', () => {
  const merged = mergeDone([part(2, 20, 10, 4), part(0, 0, 10, 10), part(1, 10, 10, 10)])
  expect(merged.map(({ start, length, received }) => [start, length, received])).toEqual([
    [0, 20, 20],
    [20, 10, 4],
  ])
})
