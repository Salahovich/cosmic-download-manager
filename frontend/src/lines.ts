import type { Download, Group } from './backend/types'
import { progressOf } from './format'

export type SectionName = 'failed' | 'finished'

/** What the list shows from top to bottom. */
export type Line =
  | { kind: 'section'; id: string; name: SectionName }
  | { kind: 'group'; id: string; group: Group; members: Download[] }
  | { kind: 'download'; id: string; download: Download; grouped: boolean }

/** More than this would make every update slow, so the rest is on other pages. */
export const PAGE_SIZE = 100

interface Parts {
  unfinished: Download[]
  failed: Download[]
  finished: Download[]
  /** Empty when the list is not grouped. */
  groups: Group[]
  /** Shows what is in collapsed groups, so that a search finds everything. */
  open: boolean
}

/**
 * Puts groups where their first download would be. What failed stays in its
 * group, and what is finished leaves it.
 */
export function linesOf({ unfinished, failed, finished, groups, open }: Parts): Line[] {
  const known = new Map(groups.map((group) => [group.id, group]))
  const members = new Map<string, Download[]>()
  const loose = (download: Download): boolean => !download.group || !known.has(download.group)
  for (const download of [...unfinished, ...failed]) {
    if (loose(download)) continue
    const list = members.get(download.group!)
    if (list) list.push(download)
    else members.set(download.group!, [download])
  }

  const lines: Line[] = []
  const add = (download: Download, grouped = false): void =>
    void lines.push({ kind: 'download', id: download.id, download, grouped })
  const placed = new Set<string>()
  const addGroup = (id: string): void => {
    if (placed.has(id)) return
    placed.add(id)
    const group = known.get(id)!
    const own = members.get(id)!
    lines.push({ kind: 'group', id: `group-${id}`, group, members: own })
    if (open || !group.collapsed) for (const download of own) add(download, true)
  }
  for (const download of unfinished) {
    if (loose(download)) add(download)
    else addGroup(download.group!)
  }
  // Groups in which everything left has failed.
  for (const id of members.keys()) addGroup(id)

  const section = (name: SectionName, downloads: Download[]): void => {
    if (!downloads.length) return
    lines.push({ kind: 'section', id: `section-${name}`, name })
    for (const download of downloads) add(download)
  }
  section('failed', failed.filter(loose))
  section('finished', finished)
  return lines
}

export const pagesOf = (lines: Line[]): number => Math.max(1, Math.ceil(lines.length / PAGE_SIZE))

/** One page of the list. A page that begins inside a section or a group shows its heading again. */
export function pageOf(lines: Line[], page: number): Line[] {
  const from = page * PAGE_SIZE
  const shown = lines.slice(from, from + PAGE_SIZE)
  const first = shown[0]
  if (first?.kind !== 'download') return shown
  for (let at = from - 1; at >= 0; at--) {
    const line = lines[at]!
    if (line.kind === 'download') continue
    if (line.kind === 'section' || first.grouped) shown.unshift(line)
    break
  }
  return shown
}

/** Everything about a group as if it were one download. Finished downloads count too. */
export interface GroupTotal {
  files: number
  finished: number
  active: number
  waiting: number
  paused: number
  failed: number
  received: number
  /** Undefined until every size is known. */
  size?: number
  /** From 0 to 1. */
  progress: number
  speed: number
  /** The best speeds of the running downloads together. */
  peak: number
}

export function totalOf(downloads: Download[]): GroupTotal {
  const count = (status: Download['status']): number =>
    downloads.reduce((total, download) => total + Number(download.status === status), 0)
  const sum = (value: (download: Download) => number): number =>
    downloads.reduce((total, download) => total + value(download), 0)
  const known = downloads.every((download) => download.size !== undefined)
  const received = sum((download) => download.received)
  const size = known ? sum((download) => download.size!) : undefined
  return {
    files: downloads.length,
    finished: count('finished'),
    active: count('active'),
    waiting: count('queued'),
    paused: count('paused'),
    failed: count('failed'),
    received,
    size,
    // Without all sizes, every file counts the same.
    progress: size
      ? Math.min(1, received / size)
      : sum((download) => progressOf(download) ?? 0) / Math.max(1, downloads.length),
    speed: sum((download) => download.speed),
    peak: sum((download) => (download.status === 'active' ? download.peakSpeed : 0)),
  }
}
