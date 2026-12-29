import { Pause, Play, Search, X } from 'lucide-react'
import { type ReactNode, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import type { Run } from './App'
import { type Filters, NO_FILTERS, passes, type Sort, sorted } from './arrange'
import { backend } from './backend'
import type { AppState, Download } from './backend/types'
import { EditDialog } from './EditDialog'
import { RemoveDialog } from './RemoveDialog'
import { Row } from './Row'
import { Titlebar } from './Titlebar'
import { Toolbar } from './Toolbar'
import { useSelection } from './useSelection'
import { inView, matches, type View, VIEW_NAMES } from './views'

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
  run: Run
  /** What is above the list. It fills the page while there are no downloads at all. */
  children: ReactNode
}

/** Keys such as Delete belong to a text field, unless it is an empty one. */
const isEditing = (target: EventTarget | null): boolean =>
  (target instanceof HTMLInputElement && target.type !== 'checkbox') ||
  target instanceof HTMLSelectElement ||
  (target instanceof HTMLTextAreaElement && target.value !== '')

export function DownloadsPage({ state, view, arrangement, onArrange, fresh, run, children }: Props) {
  const { downloads, settings } = state
  const { search, filters, sort } = arrangement
  const [opened, setOpened] = useState<string>()
  const [editing, setEditing] = useState<string[]>()
  const [removing, setRemoving] = useState<{ ids: string[]; deleteFiles: boolean }>()
  const searchBox = useRef<HTMLInputElement>(null)

  const all = downloads.filter((download) => inView(download, view))
  const shown = all.filter(
    (download) => (!search.trim() || matches(download, search.trim())) && passes(download, filters),
  )
  const failed = sorted(
    shown.filter(({ status }) => status === 'failed'),
    sort,
  )
  const finished = sorted(
    shown.filter(({ status }) => status === 'finished'),
    sort,
  )
  const unfinished = sorted(
    shown.filter(({ status }) => status !== 'finished' && status !== 'failed'),
    sort,
  )
  const order = [...unfinished, ...failed, ...finished].map(({ id }) => id).join()
  const ids = useMemo(() => (order ? order.split(',') : []), [order])
  const { selected, toggle: select, selectAll, clear } = useSelection(ids)
  const chosen = shown.filter(({ id }) => selected.has(id))
  const byIds = (wanted: string[]): Download[] => downloads.filter(({ id }) => wanted.includes(id))

  useEffect(clear, [view, clear])

  const askToRemove = useCallback(
    (ids: string[], deleteFiles: boolean) => setRemoving({ ids, deleteFiles }),
    [],
  )

  // The listener stays on the window, so it reads the latest selection here.
  const latest = useRef({ selected, busy: false })
  latest.current = { selected, busy: Boolean(editing || removing) }
  useEffect(() => {
    const keyDown = (event: KeyboardEvent): void => {
      const command = event.ctrlKey || event.metaKey
      if (command && event.key.toLowerCase() === 'f') {
        event.preventDefault()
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
        if (event.key === 'Escape' && !document.querySelector(':popover-open')) clear()
      }
    }
    window.addEventListener('keydown', keyDown)
    return () => window.removeEventListener('keydown', keyDown)
  }, [selectAll, clear, askToRemove])

  // New downloads join the end of the queue, which may be out of sight.
  useLayoutEffect(() => {
    for (const id of [fresh.at(-1), fresh[0]]) {
      if (id) document.querySelector(`[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' })
    }
  }, [fresh])

  const toggle = useCallback((id: string) => setOpened((current) => (current === id ? undefined : id)), [])
  const edit = useCallback((download: Download) => setEditing([download.id]), [])
  // Taking a finished download off the list loses nothing, so it needs no question.
  const remove = useCallback(
    (download: Download, deleteFile: boolean) => {
      const loses = download.status === 'finished' ? deleteFile : download.received > 0
      if (loses) askToRemove([download.id], true)
      else void run(() => backend.remove([download.id], { deleteFiles: deleteFile }))
    },
    [run, askToRemove],
  )

  const pausable = unfinished.filter(({ status }) => status === 'active' || status === 'queued')
  const paused = unfinished.filter(({ status }) => status === 'paused')

  const list = (entries: Download[]) => (
    <ul>
      {entries.map((entry) => (
        <Row
          key={entry.id}
          download={entry}
          open={opened === entry.id}
          selected={selected.has(entry.id)}
          arrival={fresh.includes(entry.id) ? fresh.indexOf(entry.id) : undefined}
          onToggle={toggle}
          onSelect={select}
          onEdit={edit}
          onRemove={remove}
          run={run}
        />
      ))}
    </ul>
  )

  const section = (name: View, entries: Download[], action: string, act: (ids: string[]) => Promise<void>) =>
    entries.length > 0 && (
      <section>
        <div className="section-heading">
          {view !== name && <h2>{VIEW_NAMES[name]}</h2>}
          <button className="text-button" onClick={() => run(() => act(entries.map(({ id }) => id)))}>
            {action}
          </button>
        </div>
        {list(entries)}
      </section>
    )

  return (
    <>
      <Titlebar title={VIEW_NAMES[view]}>
        {pausable.length > 1 && (
          <button
            className="button button-quiet"
            onClick={() => run(() => backend.pause(pausable.map(({ id }) => id)))}
          >
            <Pause size={15} aria-hidden /> Pause all
          </button>
        )}
        {pausable.length === 0 && paused.length > 1 && (
          <button
            className="button button-quiet"
            onClick={() => run(() => backend.resume(paused.map(({ id }) => id)))}
          >
            <Play size={15} aria-hidden /> Resume all
          </button>
        )}
        <label className="search">
          <Search size={15} aria-hidden />
          <input
            ref={searchBox}
            type="search"
            aria-label="Search downloads"
            placeholder="Search"
            value={search}
            onChange={(event) => onArrange({ search: event.target.value })}
            onKeyDown={(event) => event.key === 'Escape' && onArrange({ search: '' })}
          />
          {search && (
            <button
              className="icon-button"
              aria-label="Clear search"
              onClick={() => onArrange({ search: '' })}
            >
              <X size={14} />
            </button>
          )}
        </label>
      </Titlebar>
      <div className="top" data-alone={downloads.length === 0 || undefined}>
        {children}
      </div>
      {all.length > 0 && (
        <Toolbar
          all={all}
          shown={shown}
          selected={chosen}
          filters={filters}
          sort={sort}
          onFilters={(filters) => onArrange({ filters })}
          onSort={(sort) => onArrange({ sort })}
          onSelectAll={selectAll}
          onClear={clear}
          onEdit={(downloads) => setEditing(downloads.map(({ id }) => id))}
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
          {shown.length > 0 ? (
            <div className="list-column">
              {unfinished.length > 0 && list(unfinished)}
              {section('failed', failed, 'Try all again', (ids) => backend.resume(ids))}
              {section('finished', finished, 'Clear list', (ids) =>
                backend.remove(ids, { deleteFiles: false }),
              )}
            </div>
          ) : (
            <Empty
              view={view}
              hidden={all.length}
              onReset={() => onArrange({ search: '', filters: NO_FILTERS })}
            />
          )}
        </div>
      )}
      {editing && (
        <EditDialog
          downloads={byIds(editing)}
          globalLimit={settings.speedLimit}
          run={run}
          onClose={() => setEditing(undefined)}
        />
      )}
      {removing && byIds(removing.ids).length > 0 && (
        <RemoveDialog
          downloads={byIds(removing.ids)}
          deleteFiles={removing.deleteFiles}
          run={run}
          onClose={() => setRemoving(undefined)}
        />
      )}
    </>
  )
}

function Empty({ view, hidden, onReset }: { view: View; hidden: number; onReset: () => void }) {
  if (hidden > 0) {
    return (
      <div className="empty">
        <h2>No matches</h2>
        <p>Nothing here fits your search and filters.</p>
        <button className="button" onClick={onReset}>
          Show all
        </button>
      </div>
    )
  }
  if (view === 'failed') {
    return (
      <div className="empty">
        <h2>No failed downloads</h2>
        <p>When a download stops because of a problem, it waits here with the reason.</p>
      </div>
    )
  }
  return (
    <div className="empty">
      <h2>Nothing here yet</h2>
      <p>
        {view === 'unfinished' ? 'Every download has ended.' : 'Downloads of this kind will show up here.'}
      </p>
    </div>
  )
}
