import type { Download } from './backend/types'

const HOUR = 3_600_000
/** "2:00 AM", or "02:00" where people write it that way. */
export const clockOf = (time: number): string =>
  new Date(time).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })

/** Whether it waits for a time that is still to come. */
export const isSnoozed = ({ status, startAt }: Download, now = Date.now()): boolean =>
  status === 'queued' && startAt !== undefined && startAt > now

/** Whether it waits for its turn, and not for a time. */
export const isInLine = (download: Download): boolean =>
  download.status === 'active' || (download.status === 'queued' && !isSnoozed(download))

/** Midnight of the day that is this many days later. Not every day has 24 hours. */
export function dayAfter(time: number, days: number): number {
  const day = new Date(time)
  day.setHours(0, 0, 0, 0)
  return day.setDate(day.getDate() + days)
}

function dayName(time: number, now: number): string {
  const ahead = [0, 1, 2, 3, 4, 5, 6].findIndex((days) => dayAfter(now, days) === dayAfter(time, 0))
  if (ahead === 0) return 'Today'
  if (ahead === 1) return 'Tomorrow'
  const day = new Date(time)
  if (ahead > 0) return day.toLocaleDateString(undefined, { weekday: 'long' })
  return day.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
}

/** For a time to come: "Tomorrow, 2:00 AM". */
export const formatSoon = (time: number, now = Date.now()): string =>
  `${dayName(time, now)}, ${clockOf(time)}`

export interface Suggestion {
  name: string
  at: number
}

/** Times that most people want. */
export function suggestTimes(now: number): Suggestion[] {
  const tonight = new Date(now).setHours(22, 0, 0, 0)
  return [
    { name: 'In 1 hour', at: now + HOUR },
    { name: 'In 3 hours', at: now + 3 * HOUR },
    ...(tonight - now >= HOUR ? [{ name: 'Tonight', at: tonight }] : []),
    { name: 'Tomorrow morning', at: new Date(dayAfter(now, 1)).setHours(8, 0, 0, 0) },
  ]
}

/** The next two weeks, each day by its midnight. */
export const daysAhead = (now: number): { value: number; name: string }[] =>
  Array.from({ length: 14 }, (_, days) => {
    const value = dayAfter(now, days)
    return { value, name: dayName(value, now) }
  })

/** What a time field shows: "08:30". */
export function toClock(time: number): string {
  const at = new Date(time)
  return [at.getHours(), at.getMinutes()].map((part) => String(part).padStart(2, '0')).join(':')
}

/** A clock time on a day, or undefined for a field that is not filled in. */
export function atClock(day: number, clock: string): number | undefined {
  const [hours, minutes] = clock.split(':').map(Number)
  if (hours === undefined || minutes === undefined || Number.isNaN(hours + minutes)) return undefined
  return new Date(day).setHours(hours, minutes, 0, 0)
}

/** The next half hour that is at least 30 minutes away. */
export const nextHalfHour = (now: number): number => Math.ceil(now / (HOUR / 2) + 1) * (HOUR / 2)
