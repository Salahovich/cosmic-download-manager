import { Activity, ChevronRight, Search, X } from 'lucide-react'
import { type ReactNode, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import type { ItemProps } from './actions'
import type { Run } from './App'
import { countFilters, type Filters, NO_FILTERS, passes, type Sort, sorted } from './arrange'
import { backend } from './backend'
import type { AppState, Download, Group } from './backend/types'
import { Card } from './Card'
import { ChecksumDialog } from './ChecksumDialog'
import { DetailsDialog } from './DetailsDialog'
import { EditDialog } from './EditDialog'
import { EmptyView, NoMatches } from './Empty'
import { GroupDialog, type GroupTask } from './GroupDialog'
import { GroupHead } from './GroupHead'
import { type Line, linesOf, PAGE_SIZE, pageOf, pagesOf, type SectionName } from './lines'
import { Pager } from './Pager'
import { RemoveDialog } from './RemoveDialog'
import { Row } from './Row'
import { SnoozeDialog } from './SnoozeDialog'
import { suggestGroup } from './staged'
import { SwipeField } from './SwipeField'
import { Titlebar } from './Titlebar'
import { Toolbar } from './Toolbar'
import { useListMotion } from './useListMotion'
import { useRoomMotion } from './useRoomMotion'
import { useSelection } from './useSelection'
import { useStable } from './useStable'
import { inView, matches, type View, VIEW_NAMES } from './views'
import { isInLine } from './waiting'
import { WhenDoneButton } from './WhenDone'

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

interface Props {
  state: AppState
  view: View
  arrangement: Arrangement
  onArrange: (changes: Partial<Arrangement>) => void
  /** The downloads that were just added. */
  fresh: string[]
  /** The download to scroll to and light up. */
  revealed?: { id: string }
  run: Run
  /** What is above the list. It fills the page while there are no downloads at all. */
  children: ReactNode
}

const NO_GROUPS: Group[] = []
/** These hold one kind of download, so headings would say nothing new. */
const PLAIN_VIEWS: View[] = ['unfinished', 'failed', 'finished']

/** Keys such as Delete belong to a text field, unless it is an empty one. */
const isEditing = (target: EventTarget | null): boolean =>
  (target instanceof HTMLInputElement && target.type !== 'checkbox') ||
  (target instanceof HTMLTextAreaElement && target.value !== '')

/** Shows which one it is, in a list that may be long. */
function lightUp(line: HTMLElement | null): void {
  if (!line) return
  line.scrollIntoView({ block: 'center' })
  const light = (edge: string, wash: string): string =>
    `inset 0 0 0 1.5px ${edge}, inset 0 0 0 100vmax ${wash}`
  const [on, off] = [light('var(--accent)', 'var(--accent-wash)'), light('transparent', 'transparent')]
  line.animate(
    [
      { boxShadow: off },
      { boxShadow: on, offset: 0.08 },
      { boxShadow: on, offset: 0.7, easing: 'ease-in-out' },
      { boxShadow: off },
    ],
    2800,
  )
}

export function DownloadsPage(props: Props) {
  const { state, view, arrangement, onArrange, fresh, revealed, run, children } = props
  const { downloads, settings } = state
  const { search, filters, sort } = arrangement
  const { layout } = settings
  const [opened, setOpened] = useState<{ id: string; layout: string }>()
  const [editing, setEditing] = useState<string>()
  const [removing, setRemoving] = useState<{ ids: string[]; deleteFiles: boolean }>()
  const [grouping, setGrouping] = useState<GroupTask>()
  const [snoozing, setSnoozing] = useState<string[]>()
  const [checking, setChecking] = useState<string>()
  // Another view or another order starts at the first page again.
  const [paging, setPaging] = useState({ view, arrangement, page: 0 })
  /** It also stays open while there is something in it. */
  const [searching, setSearching] = useState(false)
  const searchBox = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLUListElement>(null)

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
  const amount = unfinished.length + failed.length + finished.length

  const narrowed = Boolean(words) || countFilters(filters) > 0
  const { closedSections } = settings
  const closed = useMemo(() => new Set(closedSections.split(' ') as SectionName[]), [closedSections])
  const lines = linesOf({
    unfinished,
    failed,
    finished,
    groups: view === 'failed' || view === 'finished' ? NO_GROUPS : state.groups,
    closed: PLAIN_VIEWS.includes(view) ? undefined : closed,
    open: narrowed,
  })
  const pages = pagesOf(lines)
  const same = paging.view === view && paging.arrangement === arrangement
  const page = same ? Math.min(paging.page, pages - 1) : 0
  const shownLines = pages > 1 ? pageOf(lines, page) : lines
  const goTo = (next: number): void => {
    setPaging({ view, arrangement, page: next })
    list.current?.closest('.list')?.scrollTo(0, 0)
  }

  const isOpen = (group: Group): boolean => narrowed || !group.collapsed
  const ids = useStable(
    lines.flatMap((line) =>
      line.kind === 'download'
        ? [line.id]
        : line.kind === 'group' && !isOpen(line.group)
          ? line.members.map(({ id }) => id)
          : [],
    ),
  )
  const { selected, toggle: select, selectMany, selectAll, clear } = useSelection(ids)
  const chosen = selected.size
    ? [...unfinished, ...failed, ...finished].filter(({ id }) => selected.has(id))
    : []
  const byIds = (wanted: string[]): Download[] => downloads.filter(({ id }) => wanted.includes(id))
  const edited = editing ? downloads.find(({ id }) => id === editing) : undefined
  const checked = checking ? downloads.find(({ id }) => id === checking) : undefined
  const openId = opened?.layout === layout ? opened.id : undefined
  const details = layout === 'cards' && openId ? downloads.find(({ id }) => id === openId) : undefined

  useEffect(clear, [view, clear])
  useListMotion(list, `${shownLines.map(({ id }) => id).join()} ${openId}`, {
    layout,
    page,
    view,
    arrangement,
  })
  useRoomMotion(list, settings.showSpeed)

  const askToRemove = useCallback(
    (ids: string[], deleteFiles: boolean) => setRemoving({ ids, deleteFiles }),
    [],
  )

  // The listener stays on the window, so it reads the latest selection here.
  const latest = useRef({ selected, busy: false })
  latest.current = {
    selected,
    busy: Boolean(edited || removing || grouping || snoozing || checked || details),
  }
  useEffect(() => {
    const keyDown = (event: KeyboardEvent): void => {
      const command = event.ctrlKey || event.metaKey
      if (command && event.key.toLowerCase() === 'f') {
        event.preventDefault()
        flushSync(() => setSearching(true))
        searchBox.current?.focus()
        return
      }
      if (latest.current.busy || isEditing(event.target)) return
      if (command && event.key.toLowerCase() === 'a') {
        event.preventDefault()
        selectAll()
      } else if (latest.current.selected.size > 0) {
        if (event.key === 'Delete') askToRemove([...latest.current.selected], false)
        // Escape closes an open panel first.
        if (event.key === 'Escape' && !document.querySelector('.panel:popover-open')) clear()
      }
    }
    window.addEventListener('keydown', keyDown)
    return () => window.removeEventListener('keydown', keyDown)
  }, [selectAll, clear, askToRemove])

  // New downloads join the end of the queue, which may be out of sight or on another page.
  const [seen, setSeen] = useState(fresh)
  if (seen !== fresh) {
    setSeen(fresh)
    const at = lines.findIndex(({ id }) => id === fresh[0])
    if (at >= 0) setPaging({ view, arrangement, page: Math.floor(at / PAGE_SIZE) })
  }
  useLayoutEffect(() => {
    for (const id of [fresh.at(-1), fresh[0]]) {
      if (id) document.querySelector(`[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' })
    }
  }, [fresh])

  // It may only be in the list a moment later, when its group or section has opened.
  const [found, setFound] = useState<typeof revealed>()
  const place = revealed && found !== revealed ? lines.findIndex(({ id }) => id === revealed.id) : -1
  if (place >= 0) {
    setFound(revealed)
    setPaging({ view, arrangement, page: Math.floor(place / PAGE_SIZE) })
  }
  useLayoutEffect(() => {
    if (found) lightUp(document.querySelector<HTMLElement>(`[data-id="${found.id}"]`))
  }, [found])

  const toggle = useCallback(
    (id: string) =>
      setOpened((current) => (current?.id === id && current.layout === layout ? undefined : { id, layout })),
    [layout],
  )
  const edit = useCallback((download: Download) => setEditing(download.id), [])
  const remove = useCallback(
    (download: Download, deleteFile: boolean) => askToRemove([download.id], deleteFile),
    [askToRemove],
  )

  const idsOf = (entries: Download[]): string[] => entries.map(({ id }) => id)

  const section = ({ name, count, open }: Extract<Line, { kind: 'section' }>): ReactNode => (
    <li key={name} className="section-heading" data-id={`section-${name}`}>
      <h2>
        <button
          aria-expanded={open}
          // A search shows everything it finds.
          disabled={narrowed}
          onClick={() => {
            const next = open ? [...closed, name] : [...closed].filter((each) => each !== name)
            void run(() => backend.updateSettings({ closedSections: next.join(' ').trim() }))
          }}
        >
          <ChevronRight size={15} className="chevron" aria-hidden />
          {VIEW_NAMES[name]} <span className="section-count">{count}</span>
        </button>
      </h2>
      {name === 'finished' && (
        <button className="text-button" onClick={() => askToRemove(idsOf(finished), false)}>
          Clear list
        </button>
      )}
    </li>
  )

  const Item = layout === 'cards' ? Card : Row
  const item = (line: Line): ReactNode => {
    if (line.kind === 'section') return section(line)
    if (line.kind === 'group') {
      const { group, members } = line
      return (
        <GroupHead
          key={line.id}
          group={group}
          members={members}
          all={downloads.filter((download) => download.group === group.id)}
          open={isOpen(group)}
          selected={selected}
          onSelect={selectMany}
          onSnooze={setSnoozing}
          onRename={(group) => setGrouping({ group })}
          onRemove={(ids) => askToRemove(ids, true)}
          run={run}
        />
      )
    }
    const { id, download, grouped } = line
    const props: ItemProps = {
      download,
      grouped,
      open: openId === id,
      selected: selected.has(id),
      arrival: fresh.includes(id) ? fresh.indexOf(id) : undefined,
      onToggle: toggle,
      onSelect: select,
      onEdit: edit,
      onSnooze: setSnoozing,
      onCheck: setChecking,
      onRemove: remove,
      run,
    }
    return <Item key={id} {...props} />
  }

  return (
    <>
      <Titlebar title={VIEW_NAMES[view]}>
        {downloads.length > 0 && (
          <WhenDoneButton
            action={state.whenDone.action}
            busy={downloads.some(({ status }) => status === 'active' || status === 'queued')}
            run={run}
          />
        )}
        {downloads.length > 0 && (
          <button
            className="icon-button"
            aria-label="Total speed"
            aria-pressed={settings.showSpeed}
            title={settings.showSpeed ? 'Hide the total speed' : 'Show the total speed'}
            onClick={() => run(() => backend.updateSettings({ showSpeed: !settings.showSpeed }))}
          >
            <Activity size={16} />
          </button>
        )}
        <SwipeField
          ref={searchBox}
          className="search"
          label="Search downloads"
          action="Search"
          hint="Search (Ctrl+F)"
          icon={<Search size={16} />}
          open={searching || search !== ''}
          onOpen={(open) => {
            setSearching(open)
            if (!open) onArrange({ search: '' })
          }}
          type="search"
          placeholder="Search"
          value={search}
          onChange={(event) => onArrange({ search: event.target.value })}
          onKeyDown={(event) => {
            if (event.key !== 'Escape') return
            onArrange({ search: '' })
            event.currentTarget.blur()
          }}
          // Not when the whole window loses the focus.
          onBlur={() => document.hasFocus() && setSearching(false)}
        >
          {search && (
            <button
              type="button"
              className="icon-button"
              aria-label="Clear search"
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => {
                setSearching(true)
                onArrange({ search: '' })
                searchBox.current?.focus()
              }}
            >
              <X size={14} />
            </button>
          )}
        </SwipeField>
      </Titlebar>
      <div className="top" data-alone={downloads.length === 0 || undefined}>
        {children}
      </div>
      {downloads.length > 0 && (
        <Toolbar
          all={all}
          shown={amount}
          selectable={ids.length}
          running={idsOf(unfinished.filter(isInLine))}
          paused={idsOf(unfinished.filter(({ status }) => status === 'paused'))}
          failed={idsOf(failed)}
          onRemoveAll={() => askToRemove(idsOf([...unfinished, ...failed, ...finished]), false)}
          selected={chosen}
          filters={filters}
          sort={sort}
          layout={layout}
          onFilters={(filters) => onArrange({ filters })}
          onSort={(sort) => onArrange({ sort })}
          onLayout={(layout) => run(() => backend.updateSettings({ layout }))}
          onSelectAll={selectAll}
          onClear={clear}
          onEdit={edit}
          onSnooze={setSnoozing}
          onGroup={(downloads) =>
            setGrouping({ ids: downloads.map(({ id }) => id), suggestion: suggestGroup(downloads) })
          }
          onRemove={(downloads) =>
            askToRemove(
              downloads.map(({ id }) => id),
              false,
            )
          }
          run={run}
        />
      )}
      {downloads.length > 0 && (
        <div className="list" data-selecting={selected.size > 0 || undefined}>
          {amount > 0 ? (
            <>
              <ul ref={list} className={layout === 'cards' ? 'lines cards' : 'lines'}>
                {shownLines.map(item)}
              </ul>
              {pages > 1 && <Pager page={page} pages={pages} onPage={goTo} />}
            </>
          ) : all.length > 0 ? (
            <NoMatches onReset={() => onArrange({ search: '', filters: NO_FILTERS })} />
          ) : (
            <EmptyView key={view} view={view} />
          )}
        </div>
      )}
      {details && <DetailsDialog download={details} run={run} onClose={() => setOpened(undefined)} />}
      {edited && (
        <EditDialog
          download={edited}
          globalLimit={settings.speedLimit}
          run={run}
          onClose={() => setEditing(undefined)}
        />
      )}
      {removing && (
        <RemoveDialog
          downloads={byIds(removing.ids)}
          deleteFiles={removing.deleteFiles}
          run={run}
          onClose={() => setRemoving(undefined)}
        />
      )}
      {snoozing && (
        <SnoozeDialog
          downloads={byIds(snoozing)}
          run={run}
          onDone={clear}
          onClose={() => setSnoozing(undefined)}
        />
      )}
      {checked && <ChecksumDialog download={checked} onClose={() => setChecking(undefined)} />}
      {grouping && (
        <GroupDialog task={grouping} run={run} onGrouped={clear} onClose={() => setGrouping(undefined)} />
      )}
    </>
  )
}
