import type { Download } from '../backend/types'
import { isComplete } from './checking'
import { comma, isolate, locale, many, rtl, t } from './lang'

const UNITS = ['bytes', 'KB', 'MB', 'GB', 'TB']

/** Counts in steps of 1024, so sizes match Windows Explorer. */
export function formatBytes(bytes: number): string {
  let value = bytes
  let unit = 0
  while (value >= 1000 && unit < UNITS.length - 1) {
    value /= 1024
    unit++
  }
  if (unit === 0) return many(Math.round(bytes), '{0} byte', '{0} bytes')
  return isolate(
    `${value < 10 ? value.toFixed(2) : value < 100 ? value.toFixed(1) : Math.round(value)} ${UNITS[unit]}`,
  )
}

export const formatSpeed = (bytesPerSecond: number): string => isolate(`${formatBytes(bytesPerSecond)}/s`)

/** For limits, which people type themselves: 6 MB/s, not 6.00 MB/s. */
export const formatLimit = (bytesPerSecond: number): string =>
  isolate(`${Number((bytesPerSecond / 1024 ** 2).toFixed(2))} MB/s`)

export const formatTimeLeft = (seconds: number): string =>
  Number.isFinite(seconds) ? t('{0} left', formatDuration(seconds)) : ''

export function formatDuration(seconds: number): string {
  if (seconds < 60) return t('{0} sec', Math.max(1, Math.round(seconds)))
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return t('{0} min', minutes)
  const hours = Math.floor(minutes / 60)
  if (hours < 48) return minutes % 60 ? t('{0} hr {1} min', hours, minutes % 60) : t('{0} hr', hours)
  return t('{0} days', Math.round(hours / 24))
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
  const clock = then.toLocaleTimeString(locale, { hour: 'numeric', minute: '2-digit' })
  const days = Math.round((startOfDay(now) - startOfDay(time)) / 86_400_000)
  if (days === 0) return clock
  if (days === 1) return t('Yesterday, {0}', clock)
  const sameYear = then.getFullYear() === new Date(now).getFullYear()
  return then.toLocaleDateString(locale, {
    day: 'numeric',
    month: 'short',
    year: sameYear ? undefined : 'numeric',
  })
}

/** The day and the time, for the column of finished downloads. */
export function formatDateTime(time: number, now = Date.now()): string {
  const then = new Date(time)
  const clock = then.toLocaleTimeString(locale, { hour: 'numeric', minute: '2-digit' })
  const days = Math.round((startOfDay(now) - startOfDay(time)) / 86_400_000)
  if (days === 0) return t('Today, {0}', clock)
  if (days === 1) return t('Yesterday, {0}', clock)
  const sameYear = then.getFullYear() === new Date(now).getFullYear()
  const day = then.toLocaleDateString(locale, {
    day: 'numeric',
    month: 'short',
    year: sameYear ? undefined : 'numeric',
  })
  return `${day}${comma}${clock}`
}

/** How much is there: "2.39 of 6.10 GB". The unit is said once when it is the same. */
export function formatAmount(download: Download): string {
  const { size, received } = download
  if (isComplete(download)) return formatBytes(size ?? received)
  if (!size) return received ? t('{0} so far', formatBytes(received)) : ''
  if (!received) return formatBytes(size)
  const [have, all] = [formatBytes(received), formatBytes(size)]
  const [number, unit] = have.split(' ')
  // Arabic says the unit with both, because the numbers stand in the other order.
  return t('{0} of {1}', !rtl && all.endsWith(` ${unit}`) ? number! : have, all)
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
