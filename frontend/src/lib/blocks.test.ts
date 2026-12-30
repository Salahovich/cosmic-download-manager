import { expect, test } from 'vitest'
import type { Part } from '../backend/types'
import { blocksOf, partAt } from './blocks'

const part = (id: number, start: number, length: number, received: number): Part => ({
  id,
  start,
  length,
  received,
  speed: 0,
})

const look = (parts: Part[], size: number, count: number): [number | undefined, number][] =>
  blocksOf(parts, size, count).map(({ part, filled }) => [part?.id, filled])

test('each block shows how much of its slice is there', () => {
  expect(look([part(0, 0, 200, 150), part(1, 200, 200, 100)], 400, 4)).toEqual([
    [0, 1],
    [0, 0.5],
    [1, 1],
    [1, 0],
  ])
})

test('a block with several stretches adds them up and belongs to the one in its middle', () => {
  expect(look([part(0, 0, 40, 40), part(1, 40, 30, 15), part(2, 70, 130, 0)], 200, 2)).toEqual([
    [1, 0.55],
    [2, 0],
  ])
})

test('where nobody has begun, a block belongs to nobody', () => {
  expect(look([part(0, 0, 100, 100)], 300, 3)).toEqual([
    [0, 1],
    [undefined, 0],
    [undefined, 0],
  ])
  expect(look([], 300, 2)).toEqual([
    [undefined, 0],
    [undefined, 0],
  ])
})

test('a complete file has only full blocks, also when the size cannot be divided', () => {
  const blocks = blocksOf([part(0, 0, 333, 333), part(1, 333, 668, 668)], 1001, 372)
  expect(blocks.every(({ filled }) => filled === 1)).toBe(true)
})

test('a block that misses a byte is not full', () => {
  expect(blocksOf([part(0, 0, 1000, 999)], 1000, 1)[0]!.filled).toBeLessThan(1)
})

test('finds the stretch of a byte', () => {
  const parts = [part(0, 0, 10, 0), part(1, 10, 10, 0)]
  expect(partAt(parts, 9)?.id).toBe(0)
  expect(partAt(parts, 10)?.id).toBe(1)
  expect(partAt(parts, 20)).toBeUndefined()
})
