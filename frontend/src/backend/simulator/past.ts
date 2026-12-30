import { startOfHour, summarise } from '../stats'
import type { Download, FileRecord, HourRecord, Stats } from '../types'
import { sampleHistory } from './history'

const recordOf = (download: Download): FileRecord => ({
  name: download.name,
  url: download.url,
  kind: download.kind,
  size: download.size ?? download.received,
  seconds: download.seconds,
  peakSpeed: download.peakSpeed,
  finishedAt: download.finishedAt!,
})

/** Everything that was downloaded, for the statistics. */
export class Past {
  private files: FileRecord[]
  private hours: HourRecord[]

  constructor(downloads: Download[]) {
    const finished = downloads.filter((download) => download.status === 'finished')
    const past = downloads.length ? sampleHistory(Date.now()) : { files: [], hours: [] }
    this.files = [...past.files, ...finished.map(recordOf)]
    this.hours = past.hours
  }

  stats(days: number): Stats {
    return summarise(this.files, this.hours, days, Date.now())
  }

  clear(): void {
    this.files = []
    this.hours = []
  }

  /** Adds this step to the statistics. */
  remember(before: Download[], after: Download[], seconds: number): void {
    const bytes = after.reduce((total, { received }, at) => total + received - before[at]!.received, 0)
    const at = startOfHour(Date.now())
    const last = this.hours.at(-1)
    const hour = last?.at === at ? last : { at, bytes: 0, seconds: 0, peakSpeed: 0 }
    this.hours = [
      ...(hour === last ? this.hours.slice(0, -1) : this.hours),
      {
        at,
        bytes: hour.bytes + bytes,
        seconds: hour.seconds + seconds,
        peakSpeed: Math.max(hour.peakSpeed, bytes / seconds),
      },
    ]
    const finished = after.filter(
      (download, index) => download.status === 'finished' && before[index]!.status !== 'finished',
    )
    if (finished.length) this.files = [...this.files, ...finished.map(recordOf)]
  }
}
