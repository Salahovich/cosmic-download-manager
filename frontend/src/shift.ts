import type { Part } from './backend/types'

/** The speeds at the red and the blue end of the colours. */
export interface Scale {
  slowest: number
  fastest: number
}

/**
 * Goes from the slowest to the fastest running connection. It always covers at
 * least 10% each way, so connections that are nearly equal look nearly equal.
 */
export function scaleOf(parts: Part[]): Scale {
  const speeds = parts.filter((part) => !isDone(part)).map((part) => part.speed)
  if (!speeds.length) return { slowest: 0, fastest: 0 }
  const slowest = Math.min(...speeds)
  const fastest = Math.max(...speeds)
  const middle = (slowest + fastest) / 2
  return { slowest: Math.min(slowest, middle * 0.9), fastest: Math.max(fastest, middle * 1.1) }
}

/**
 * Where a speed is on the scale, from -1 (slowest) to 1 (fastest). Like light
 * from a star: what comes at you fast turns blue, what lags behind turns red.
 */
export function shiftOf(speed: number, { slowest, fastest }: Scale): number {
  if (fastest <= slowest) return 0
  return ((speed - slowest) / (fastest - slowest)) * 2 - 1
}

/**
 * How near a download is to the fastest it has been, on the same scale. A limit
 * of its own counts as the fastest it can be, so it does not look slow for it.
 */
export function paceOf(speed: number, peak: number, limit: number | null): number {
  const best = Math.min(peak, limit || Infinity)
  if (!best || !Number.isFinite(best)) return 1
  return Math.min(1, Math.max(-1, ((speed / best - 0.15) / 0.75) * 2 - 1))
}

/** In ten steps each way, so small wobbles in speed do not make the colours flicker. */
export function shiftColor(shift: number): string {
  const edge = shift < 0 ? 'var(--shift-slow)' : 'var(--shift-fast)'
  return `color-mix(in oklab, ${edge} ${Math.round(Math.abs(shift) * 10) * 10}%, var(--shift-even))`
}

export const isDone = (part: Part): boolean => part.received >= part.length

export function averageSpeed(parts: Part[]): number {
  const busy = parts.filter((part) => !isDone(part))
  return busy.length ? busy.reduce((sum, part) => sum + part.speed, 0) / busy.length : 0
}

/** Joins finished neighbours, so a long download does not end as hundreds of slivers. */
export function mergeDone(parts: Part[]): Part[] {
  const merged: Part[] = []
  for (const part of parts.toSorted((a, b) => a.start - b.start)) {
    const last = merged.at(-1)
    if (last && isDone(last) && isDone(part) && last.start + last.length === part.start) {
      merged[merged.length - 1] = {
        ...last,
        length: last.length + part.length,
        received: last.received + part.received,
      }
    } else {
      merged.push(part)
    }
  }
  return merged
}
