import type { Download, Kind } from '../backend/types'
import { progressOf } from '../lib/format'
import { siteOf } from '../lib/sites'
import { t } from '../lib/lang'

const MB = 1024 * 1024
const DAY = 86_400_000

export type SortKey = 'default' | 'added' | 'name' | 'size' | 'progress' | 'speed' | 'site'

export interface Sort {
  key: SortKey
  descending: boolean
}

interface SortChoice {
  label: string
  /** What the two directions are called. The default order has none. */
  ascending?: string
  descending?: string
  /** The direction people expect first. */
  startsDescending: boolean
}

export const SORTS: Record<SortKey, SortChoice> = {
  default: { label: t('Default order'), startsDescending: false },
  added: {
    label: t('Date added'),
    ascending: t('Oldest first'),
    descending: t('Newest first'),
    startsDescending: true,
  },
  name: { label: t('Name'), ascending: t('A to Z'), descending: t('Z to A'), startsDescending: false },
  size: {
    label: t('Size'),
    ascending: t('Smallest first'),
    descending: t('Largest first'),
    startsDescending: true,
  },
  progress: {
    label: t('Progress'),
    ascending: t('Least first'),
    descending: t('Most first'),
    startsDescending: true,
  },
  speed: {
    label: t('Speed'),
    ascending: t('Slowest first'),
    descending: t('Fastest first'),
    startsDescending: true,
  },
  site: { label: t('Website'), ascending: t('A to Z'), descending: t('Z to A'), startsDescending: false },
}

export const SIZES = {
  any: t('Any size'),
  small: t('Under 100 MB'),
  medium: '100 MB to 1 GB',
  large: t('Over 1 GB'),
}
export const AGES = {
  any: t('Any time'),
  day: t('Last 24 hours'),
  week: t('Last 7 days'),
  month: t('Last 30 days'),
}
const AGE_LIMITS = { any: Infinity, day: DAY, week: 7 * DAY, month: 30 * DAY }

export interface Filters {
  /** Website names. Empty means all of them. */
  sites: string[]
  kinds: Kind[]
  /** Names of AI agents that asked for them. */
  agents: string[]
  size: keyof typeof SIZES
  age: keyof typeof AGES
}

export const NO_FILTERS: Filters = { sites: [], kinds: [], agents: [], size: 'any', age: 'any' }

/** Which downloads the list shows, and in which order. */
export interface Arrangement {
  search: string
  filters: Filters
  sort: Sort
}

export const PLAIN: Arrangement = {
  search: '',
  filters: NO_FILTERS,
  sort: { key: 'default', descending: false },
}

export const countFilters = ({ sites, kinds, agents, size, age }: Filters): number =>
  Number(sites.length > 0) +
  Number(kinds.length > 0) +
  Number(agents.length > 0) +
  Number(size !== 'any') +
  Number(age !== 'any')

export function passes(download: Download, filters: Filters, now = Date.now()): boolean {
  const { sites, kinds, agents, size, age } = filters
  return (
    (sites.length === 0 || sites.includes(siteOf(download.url).name)) &&
    (kinds.length === 0 || kinds.includes(download.kind)) &&
    (agents.length === 0 || (download.agent !== undefined && agents.includes(download.agent))) &&
    (size === 'any' || (download.size !== undefined && sizeRange(download.size) === size)) &&
    now - download.addedAt <= AGE_LIMITS[age]
  )
}

const sizeRange = (size: number): keyof typeof SIZES =>
  size < 100 * MB ? 'small' : size <= 1024 * MB ? 'medium' : 'large'

/** A finished download has no current speed, so the one it had counts. */
const speedOf = ({ speed, seconds, received }: Download): number =>
  speed || (seconds ? received / seconds : 0)

const compareText = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' }).compare

const COMPARE: Record<Exclude<SortKey, 'default'>, (a: Download, b: Download) => number> = {
  added: (a, b) => a.addedAt - b.addedAt,
  name: (a, b) => compareText(a.name, b.name),
  size: (a, b) => (a.size ?? 0) - (b.size ?? 0),
  progress: (a, b) => (progressOf(a) ?? 0) - (progressOf(b) ?? 0),
  speed: (a, b) => speedOf(a) - speedOf(b),
  site: (a, b) => compareText(siteOf(a.url).name, siteOf(b.url).name),
}

/** By default unfinished downloads stand in the order they run, and finished ones start with the latest. */
function inDefaultOrder(a: Download, b: Download): number {
  return a.finishedAt && b.finishedAt ? b.finishedAt - a.finishedAt : a.addedAt - b.addedAt
}

export function sorted(downloads: Download[], { key, descending }: Sort): Download[] {
  if (key === 'default') return downloads.toSorted(inDefaultOrder)
  const compare = COMPARE[key]
  return downloads.toSorted((a, b) => (descending ? compare(b, a) : compare(a, b)) || inDefaultOrder(a, b))
}
