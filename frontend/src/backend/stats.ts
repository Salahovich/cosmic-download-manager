import type { DayStats, FileRecord, HourRecord, Stats } from './types'
import { siteOf } from '../lib/sites'

// The engine and the simulator both keep these records; the sums are made here.

export const startOfHour = (time: number): number => new Date(time).setMinutes(0, 0, 0)
const startOfDay = (time: number): number => new Date(time).setHours(0, 0, 0, 0)

/** The start of the day some days earlier. Counts dates, because days can have 23 or 25 hours. */
function daysBefore(time: number, days: number): number {
  const date = new Date(startOfDay(time))
  return date.setDate(date.getDate() - days)
}

export function summarise(files: FileRecord[], hours: HourRecord[], days: number, now: number): Stats {
  const from = daysBefore(now, days - 1)
  const earlier = daysBefore(now, 2 * days - 1)
  const recentFiles = files.filter((file) => file.finishedAt >= from)
  const recentHours = hours.filter((hour) => hour.at >= from)
  const before = total(hours.filter((hour) => hour.at >= earlier && hour.at < from))
  const all = total(recentHours)
  const peak = most(recentHours, (hour) => hour.peakSpeed)
  const count = recentFiles.length || 1

  return {
    files: recentFiles.length,
    bytes: all.bytes,
    averageSpeed: all.averageSpeed ?? 0,
    earlierAverageSpeed: before.averageSpeed,
    averageSeconds: recentFiles.reduce((sum, file) => sum + file.seconds, 0) / count,
    averageSize: recentFiles.reduce((sum, file) => sum + file.size, 0) / count,
    peak: peak && { speed: peak.peakSpeed, at: peak.at },
    largest: most(recentFiles, (file) => file.size),
    longest: most(recentFiles, (file) => file.seconds),
    fastest: most(recentFiles, (file) => file.size / file.seconds),
    days: Array.from({ length: days }, (_, index): DayStats => {
      const at = daysBefore(now, days - 1 - index)
      const own = recentHours.filter((hour) => startOfDay(hour.at) === at)
      return { at, ...total(own) }
    }),
    hours: Array.from(
      { length: 24 },
      (_, clock) => total(recentHours.filter((hour) => new Date(hour.at).getHours() === clock)).averageSpeed,
    ),
    kinds: group(recentFiles, (file) => file.kind).map(({ key, sample, ...rest }) => ({
      kind: key,
      ...rest,
    })),
    sites: group(recentFiles, (file) => siteOf(file.url).name).map(({ key, sample, ...rest }) => ({
      url: sample.url,
      ...rest,
    })),
  }
}

/** Speeds are bytes over busy seconds, so idle time does not make the internet look slow. */
function total(hours: HourRecord[]): Omit<DayStats, 'at'> {
  const bytes = hours.reduce((sum, hour) => sum + hour.bytes, 0)
  const seconds = hours.reduce((sum, hour) => sum + hour.seconds, 0)
  if (seconds === 0) return { bytes }
  return { bytes, averageSpeed: bytes / seconds, peakSpeed: Math.max(...hours.map((hour) => hour.peakSpeed)) }
}

function most<Item>(items: Item[], value: (item: Item) => number): Item | undefined {
  return items.reduce<Item | undefined>(
    (best, item) => (best === undefined || value(item) > value(best) ? item : best),
    undefined,
  )
}

/** Largest number of files first. */
function group<Key extends string>(files: FileRecord[], keyOf: (file: FileRecord) => Key) {
  const groups = new Map<Key, { key: Key; sample: FileRecord; files: number; bytes: number }>()
  for (const file of files) {
    const key = keyOf(file)
    const own = groups.get(key) ?? { key, sample: file, files: 0, bytes: 0 }
    groups.set(key, { ...own, files: own.files + 1, bytes: own.bytes + file.size })
  }
  return [...groups.values()].toSorted((a, b) => b.files - a.files || b.bytes - a.bytes)
}
