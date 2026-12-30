import { useMemo, useState } from 'react'
import type { AppState, Download, Group } from '../backend/types'
import { linesOf, PAGE_SIZE, pageOf, pagesOf, type SectionName } from '../lib/lines'
import { inView, matches, type View } from '../lib/views'
import { type Arrangement, countFilters, passes, sorted } from './arrange'
import { useStable } from './useStable'

const NO_GROUPS: Group[] = []
/** These hold one kind of download, so headings would say nothing new. */
const PLAIN_VIEWS: View[] = ['unfinished', 'failed', 'finished']

/** What the list shows: the downloads of this view, narrowed, sorted, in sections and groups, one page of it. */
export function useLines({ downloads, groups, settings }: AppState, view: View, arrangement: Arrangement) {
  const { search, filters, sort } = arrangement
  // Another view or another order starts at the first page again.
  const [paging, setPaging] = useState({ view, arrangement, page: 0 })

  // Finished downloads can be many and hardly ever change, so they are only arranged when they do.
  const all = useStable(downloads.filter((download) => inView(download, view)))
  const words = search.trim()
  const narrow = (entries: Download[]): Download[] =>
    sorted(
      entries.filter((download) => (!words || matches(download, words)) && passes(download, filters)),
      sort,
    )
  const allFinished = useStable(all.filter(({ status }) => status === 'finished'))
  const allFailed = useStable(all.filter(({ status }) => status === 'failed'))
  const finished = useMemo(() => narrow(allFinished), [allFinished, words, filters, sort])
  const failed = useMemo(() => narrow(allFailed), [allFailed, words, filters, sort])
  const unfinished = narrow(all.filter(({ status }) => status !== 'finished' && status !== 'failed'))

  const narrowed = Boolean(words) || countFilters(filters) > 0
  const { closedSections } = settings
  const closed = useMemo(() => new Set(closedSections.split(' ') as SectionName[]), [closedSections])
  const lines = linesOf({
    unfinished,
    failed,
    finished,
    groups: view === 'failed' || view === 'finished' ? NO_GROUPS : groups,
    closed: PLAIN_VIEWS.includes(view) ? undefined : closed,
    open: narrowed,
  })
  const pages = pagesOf(lines)
  const same = paging.view === view && paging.arrangement === arrangement
  const page = same ? Math.min(paging.page, pages - 1) : 0
  const isOpen = (group: Group): boolean => narrowed || !group.collapsed
  /** Every download that is not in something that is closed. */
  const ids = useStable(
    lines.flatMap((line) =>
      line.kind === 'download'
        ? [line.id]
        : line.kind === 'group' && !isOpen(line.group)
          ? line.members.map(({ id }) => id)
          : [],
    ),
  )
  return {
    /** The whole view, before the search and the filters. */
    all,
    unfinished,
    failed,
    finished,
    /** All that is left, in the order of the sections. */
    shown: [...unfinished, ...failed, ...finished],
    /** Whether a search or a filter hides something. It also opens everything. */
    narrowed,
    closed,
    isOpen,
    ids,
    lines: pages > 1 ? pageOf(lines, page) : lines,
    pages,
    page,
    goTo: (next: number): void => setPaging({ view, arrangement, page: next }),
    /** Turns to the page with this download. Returns false when it is not in the list. */
    turnTo: (id: string): boolean => {
      const at = lines.findIndex((line) => line.id === id)
      if (at >= 0) setPaging({ view, arrangement, page: Math.floor(at / PAGE_SIZE) })
      return at >= 0
    },
  }
}

export type Lines = ReturnType<typeof useLines>
