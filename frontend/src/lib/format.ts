import type { Download } from '../backend/types'
import { isComplete } from './checking'

const UNITS = ['bytes', 'KB', 'MB', 'GB', 'TB']

/** Counts in steps of 1024, so sizes match Windows Explorer. */
export function formatBytes(bytes: number): string {
  let value = bytes
  let unit = 0
  while (value >= 1000 && unit < UNITS.length - 1) {
    value /= 1024
    unit++
  }
  if (unit === 0) return bytes === 1 ? '1 byte' : `${Math.round(bytes)} bytes`
  return `${value < 10 ? value.toFixed(2) : value < 100 ? value.toFixed(1) : Math.round(value)} ${UNITS[unit]}`
}

export const formatSpeed = (bytesPerSecond: number): string => `${formatBytes(bytesPerSecond)}/s`

/** For limits, which people type themselves: 6 MB/s, not 6.00 MB/s. */
export const formatLimit = (bytesPerSecond: number): string =>
  `${Number((bytesPerSecond / 1024 ** 2).toFixed(2))} MB/s`

export const formatTimeLeft = (seconds: number): string =>
  Number.isFinite(seconds) ? `${formatDuration(seconds)} left` : ''

export function formatDuration(seconds: number): string {
  if (seconds < 60) return `${Math.max(1, Math.round(seconds))} sec`
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes} min`
  const hours = Math.floor(minutes / 60)
  if (hours < 48) return minutes % 60 ? `${hours} hr ${minutes % 60} min` : `${hours} hr`
  return `${Math.round(hours / 24)} days`
}

/** The last folder of a path, which is all a label shows: Downloads, or D: for a whole drive. */
export function folderName(path: string): string {
  const parts = path.split(/[\\/]+/).filter(Boolean)
  return parts.at(-1) ?? path
}

/** For the length of a video: 3:07 or 1:02:45. */
export function formatClock(seconds: number): string {
  const whole = Math.round(seconds)
  const [hours, minutes, rest] = [Math.floor(whole / 3600), Math.floor(whole / 60) % 60, whole % 60]
  const two = (value: number): string => String(value).padStart(2, '0')
  return hours ? `${hours}:${two(minutes)}:${two(rest)}` : `${minutes}:${two(rest)}`
}

export function formatWhen(time: number, now = Date.now()): string {
  const then = new Date(time)
  const clock = then.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })
  const days = Math.round((startOfDay(now) - startOfDay(time)) / 86_400_000)
  if (days === 0) return clock
  if (days === 1) return `Yesterday, ${clock}`
  const sameYear = then.getFullYear() === new Date(now).getFullYear()
  return then.toLocaleDateString(undefined, {
    day: 'numeric',
    month: 'short',
    year: sameYear ? undefined : 'numeric',
  })
}

/** The day and the time, for the column of finished downloads. */
export function formatDateTime(time: number, now = Date.now()): string {
  const then = new Date(time)
  const clock = then.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })
  const days = Math.round((startOfDay(now) - startOfDay(time)) / 86_400_000)
  if (days === 0) return `Today, ${clock}`
  if (days === 1) return `Yesterday, ${clock}`
  const sameYear = then.getFullYear() === new Date(now).getFullYear()
  const day = then.toLocaleDateString(undefined, {
    day: 'numeric',
    month: 'short',
    year: sameYear ? undefined : 'numeric',
  })
  return `${day}, ${clock}`
}

/** How much is there: "2.39 of 6.10 GB". The unit is said once when it is the same. */
export function formatAmount(download: Download): string {
  const { size, received } = download
  if (isComplete(download)) return formatBytes(size ?? received)
  if (!size) return received ? `${formatBytes(received)} so far` : ''
  if (!received) return formatBytes(size)
  const [have, all] = [formatBytes(received), formatBytes(size)]
  const [number, unit] = have.split(' ')
  return `${all.endsWith(` ${unit}`) ? number : have} of ${all}`
}

const startOfDay = (time: number): number => new Date(time).setHours(0, 0, 0, 0)

/** From 0 to 1, or undefined when the size is not known. */
export function progressOf(download: Download): number | undefined {
  if (download.status === 'finished') return 1
  if (!download.size) return undefined
  return Math.min(1, download.received / download.size)
}

/** In bytes a second, from the first to the last byte. */
export const averageOf = ({ size, received, seconds }: Download): number =>
  seconds > 0 ? (received || size || 0) / seconds : 0

export function timeLeftOf({ size, received, speed }: Download): string {
  return size && speed > 0 ? formatTimeLeft((size - received) / speed) : ''
}
