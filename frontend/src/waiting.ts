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
  const sameYear = day.getFullYear() === new Date(now).getFullYear()
  return day.toLocaleDateString(undefined, {
    day: 'numeric',
    month: 'short',
    year: sameYear ? undefined : 'numeric',
  })
}

/** For a time to come: "Tomorrow, 2:00 AM". */
export const formatSoon = (time: number, now = Date.now()): string =>
  `${dayName(time, now)}, ${clockOf(time)}`

export interface Suggestion {
  name: 'In 1 hour' | 'In 3 hours' | 'Tonight' | 'Tomorrow morning'
  at: number
}

/** Times that most people want. */
export function suggestTimes(now: number): Suggestion[] {
  const tonight = new Date(now).setHours(22, 0, 0, 0)
  return [
    { name: 'In 1 hour', at: now + HOUR },
    { name: 'In 3 hours', at: now + 3 * HOUR },
    ...(tonight - now >= HOUR ? [{ name: 'Tonight', at: tonight } as const] : []),
    { name: 'Tomorrow morning', at: new Date(dayAfter(now, 1)).setHours(8, 0, 0, 0) },
  ]
}

/** Midnight of the first day of the month that is this many months later. */
export function monthAfter(time: number, months: number): number {
  const day = new Date(time)
  return new Date(day.getFullYear(), day.getMonth() + months, 1).getTime()
}

/** The day a week starts with where the person lives: 0 for Sunday, 1 for Monday, 6 for Saturday. */
export function firstWeekday(): number {
  // Not every version of TypeScript knows it yet.
  const locale = new Intl.Locale(navigator.language) as Intl.Locale & {
    getWeekInfo?: () => { firstDay: number }
  }
  return (locale.getWeekInfo?.().firstDay ?? 7) % 7
}

/** Six whole weeks with the month in them, each day by its midnight. */
export function monthDays(month: number, first: number): number[] {
  const before = (new Date(month).getDay() - first + 7) % 7
  return Array.from({ length: 42 }, (_, day) => dayAfter(month, day - before))
}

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

/** The half hour on the clock after a time, and the one before it. */
export const halfHourAfter = (time: number): number => (Math.floor(time / (HOUR / 2)) + 1) * (HOUR / 2)
export const halfHourBefore = (time: number): number => (Math.ceil(time / (HOUR / 2)) - 1) * (HOUR / 2)

/** The next half hour that is at least 30 minutes away. */
export const nextHalfHour = (now: number): number => Math.ceil(now / (HOUR / 2) + 1) * (HOUR / 2)
