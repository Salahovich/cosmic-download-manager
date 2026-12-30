import type { Kind } from './download'

/** A finished download as the statistics remember it, even after it left the list. */
export interface FileRecord {
  name: string
  url: string
  kind: Kind
  size: number
  seconds: number
  peakSpeed: number
  finishedAt: number
}

/** Everything downloaded during one clock hour, by all downloads together. */
export interface HourRecord {
  /** The start of the hour. */
  at: number
  bytes: number
  /** Seconds in which at least one download was running. */
  seconds: number
  peakSpeed: number
}

export interface DayStats {
  at: number
  bytes: number
  /** Undefined on days without downloads. */
  averageSpeed?: number
  peakSpeed?: number
}

interface GroupStats {
  files: number
  bytes: number
}

export interface Stats {
  files: number
  bytes: number
  averageSpeed: number
  /** The average of the same number of days before, to compare with. */
  earlierAverageSpeed?: number
  /** Average time one file took. */
  averageSeconds: number
  averageSize: number
  peak?: { speed: number; at: number }
  largest?: FileRecord
  longest?: FileRecord
  fastest?: FileRecord
  days: DayStats[]
  /** Average speed for each hour of the day, from midnight. Undefined without downloads. */
  hours: (number | undefined)[]
  kinds: (GroupStats & { kind: Kind })[]
  /** One entry for each website, with one of its links to find its name and icon. */
  sites: (GroupStats & { url: string })[]
}
