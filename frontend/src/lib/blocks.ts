import type { Part } from '../backend/types'

/** An equal slice of the file. Many of them together are the whole. */
export interface Block {
  /** The stretch that its middle is in, or undefined when nobody has begun there. */
  part?: Part
  /** How much of it is there, from 0 to 1, in steps that can be seen. */
  filled: number
}

const STEPS = 20

/** Cuts a file into so many blocks. The parts have to be in the order of the file. */
export function blocksOf(parts: Part[], size: number, count: number): Block[] {
  const length = size / count
  let first = 0
  return Array.from({ length: count }, (_, index) => {
    const from = index * length
    const to = from + length
    while (first < parts.length && endOf(parts[first]!) <= from) first++
    let received = 0
    let owner: Part | undefined
    for (let at = first; at < parts.length && parts[at]!.start < to; at++) {
      const part = parts[at]!
      received += Math.max(0, Math.min(to, part.start + part.received) - Math.max(from, part.start))
      if (holds(part, from + length / 2)) owner = part
    }
    // Full only when all of it is there. The little bit more is for rounding.
    return { part: owner, filled: Math.floor((received / length) * STEPS + 1e-6) / STEPS }
  })
}

/** The stretch with this byte of the file. */
export const partAt = (parts: Part[], byte: number): Part | undefined =>
  parts.find((part) => holds(part, byte))

const endOf = ({ start, length }: Part): number => start + length

const holds = (part: Part, byte: number): boolean => byte >= part.start && byte < endOf(part)
