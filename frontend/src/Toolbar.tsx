import {
  AlarmClock,
  ArrowDownUp,
  Check,
  Group as GroupIcon,
  LayoutGrid,
  LayoutList,
  Link,
  ListFilter,
  type LucideIcon,
  Pause,
  Pencil,
  Play,
  RotateCw,
  Trash2,
  X,
} from 'lucide-react'
import { useRef } from 'react'
import type { Run } from './App'
import {
  AGES,
  countFilters,
  type Filters,
  NO_FILTERS,
  SIZES,
  SORTS,
  type Sort,
  type SortKey,
} from './arrange'
import { backend } from './backend'
import { isChecking, isComplete } from './checking'
import type { Download, Layout } from './backend/types'
import { Checkbox } from './Checkbox'
import { KindIcon } from './KindIcon'
import { Popover } from './Popover'
import { Select } from './Select'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'
import { copy } from './Toast'
import { useSlidingMark } from './useSlidingMark'
import { KINDS, VIEW_NAMES } from './views'
import { isSnoozed } from './waiting'

interface Props {
  /** Every download in this view, before the filters. */
  all: Download[]
  /** How many are left after the search and the filters. */
  shown: number
  /** How many of those are not in something that is closed. */
  selectable: number
  /** What the buttons for everything work on. */
  running: string[]
  paused: string[]
  failed: string[]
  onRemoveAll: () => void
  selected: Download[]
  filters: Filters
  sort: Sort
  layout: Layout
  onFilters: (filters: Filters) => void
  onSort: (sort: Sort) => void
  onLayout: (layout: Layout) => void
  onSelectAll: () => void
  onClear: () => void
  onEdit: (download: Download) => void
  onSnooze: (ids: string[]) => void
  onGroup: (downloads: Download[]) => void
  onRemove: (downloads: Download[]) => void
  run: Run
}

/** Above the list: what to show and in which order, or what to do with the selected rows. */
export function Toolbar(props: Props) {
  const { all, shown, selectable, selected, filters, sort, onSelectAll, onClear } = props
  const everything = selected.length === selectable && selectable > 0
  return (
    <div className="toolbar" role="toolbar" aria-label="Downloads">
      <Checkbox
        label={everything ? 'Clear selection' : 'Select all'}
        checked={everything}
        mixed={selected.length > 0 && !everything}
        disabled={selectable === 0}
        onChange={everything ? onClear : onSelectAll}
      />
      {selected.length > 0 ? (
        <SelectionActions {...props} />
      ) : (
        <>
          <span className="toolbar-count">
            {shown === all.length ? count(all.length) : `${shown} of ${count(all.length)}`}
          </span>
          {countFilters(filters) > 0 && (
            <button className="text-button" onClick={() => props.onFilters(NO_FILTERS)}>
              Clear filters
            </button>
          )}
          <EverythingActions {...props} />
          <div className="toolbar-end">
            <FilterButton all={all} filters={filters} onFilters={props.onFilters} />
            <SortButton sort={sort} onSort={props.onSort} />
            <LayoutButtons layout={props.layout} onLayout={props.onLayout} />
          </div>
        </>
      )}
    </div>
  )
}

const count = (downloads: number): string => (downloads === 1 ? '1 download' : `${downloads} downloads`)

const LAYOUTS: Record<Layout, { name: string; icon: LucideIcon }> = {
  list: { name: 'List', icon: LayoutList },
  cards: { name: 'Icons', icon: LayoutGrid },
}

function LayoutButtons({ layout, onLayout }: Pick<Props, 'layout' | 'onLayout'>) {
  const root = useRef<HTMLDivElement>(null)
  useSlidingMark(root, layout)
  return (
    <div ref={root} className="layouts" role="radiogroup" aria-label="View">
      {(Object.keys(LAYOUTS) as Layout[]).map((key) => {
        const { name, icon: Icon } = LAYOUTS[key]
        return (
          <button
            key={key}
            role="radio"
            className="icon-button"
            aria-label={name}
            title={name}
            aria-checked={key === layout}
            onClick={() => onLayout(key)}
          >
            <Icon size={16} />
          </button>
        )
      })}
    </div>
  )
}

interface ActionProps {
  label: string
  icon: LucideIcon
  danger?: boolean
  /** Why the button has nothing to do. It stays where it is, but dimmed. */
  idle?: string | false
  onClick: () => void
}

const Action = (props: ActionProps) => (
  <button
    className={`button button-quiet${props.danger ? ' button-quiet-danger' : ''}`}
    title={props.idle || props.label}
    aria-label={props.label}
    disabled={Boolean(props.idle)}
    onClick={props.onClick}
  >
    <props.icon size={15} aria-hidden /> <span className="button-label">{props.label}</span>
  </button>
)

/** While nothing is selected, the buttons work on the whole list. */
function EverythingActions({ running, paused, failed, shown, onRemoveAll, run }: Props) {
  return (
    <>
      <Action
        label="Pause all"
        icon={Pause}
        idle={running.length === 0 && 'Nothing to pause'}
        onClick={() => run(() => backend.pause(running))}
      />
      <Action
        label="Resume all"
        icon={Play}
        idle={paused.length === 0 && 'Nothing to resume'}
        onClick={() => run(() => backend.resume(paused))}
      />
      <Action
        label="Retry all"
        icon={RotateCw}
        idle={failed.length === 0 && 'Nothing to retry'}
        onClick={() => run(() => backend.resume(failed))}
      />
      <Action
        label="Remove all"
        icon={Trash2}
        danger
        idle={shown === 0 && 'Nothing to remove'}
        onClick={onRemoveAll}
      />
    </>
  )
}

function SelectionActions({ selected, onClear, onEdit, onSnooze, onGroup, onRemove, run }: Props) {
  const ids = (statuses: Download['status'][]): string[] =>
    selected
      .filter((download) => statuses.includes(download.status) && !isChecking(download))
      .map((download) => download.id)
  const running = ids(['active', 'queued'])
  const stopped = ids(['paused', 'failed'])
  const snoozed = selected.filter((download) => isSnoozed(download)).map(({ id }) => id)
  const unfinished = selected.filter((download) => !isComplete(download))
  const oneGroup = unfinished.every(({ group }) => group && group === unfinished[0]!.group)

  return (
    <>
      <span className="toolbar-count toolbar-selected" aria-live="polite">
        {selected.length} selected
      </span>
      <Action
        label="Pause"
        icon={Pause}
        idle={running.length === 0 && 'Nothing to pause'}
        onClick={() => run(() => backend.pause(running))}
      />
      <Action
        label="Resume"
        icon={Play}
        idle={stopped.length + snoozed.length === 0 && 'Nothing to resume'}
        onClick={() =>
          run(async () => {
            if (stopped.length) await backend.resume(stopped)
            if (snoozed.length) await backend.startNow(snoozed)
          })
        }
      />
      <Action
        label="Snooze"
        icon={AlarmClock}
        idle={unfinished.length === 0 && 'Nothing to snooze'}
        onClick={() => onSnooze(unfinished.map(({ id }) => id))}
      />
      <Action
        label="Group"
        icon={GroupIcon}
        idle={
          unfinished.length < 2
            ? 'Select two or more unfinished downloads'
            : oneGroup && 'Already together in a group'
        }
        onClick={() => onGroup(unfinished)}
      />
      <Action
        label="Edit"
        icon={Pencil}
        idle={selected.length > 1 && 'Only one download can be edited at a time'}
        onClick={() => onEdit(selected[0]!)}
      />
      <Action
        label="Copy links"
        icon={Link}
        onClick={() =>
          run(() =>
            copy(
              selected.map((download) => download.url).join('\n'),
              selected.length === 1 ? 'Link' : `${selected.length} links`,
            ),
          )
        }
      />
      <Action label="Remove" icon={Trash2} danger onClick={() => onRemove(selected)} />
      <button
        className="icon-button toolbar-end"
        aria-label="Clear selection"
        title="Clear selection"
        onClick={onClear}
      >
        <X size={16} />
      </button>
    </>
  )
}

function SortButton({ sort, onSort }: { sort: Sort; onSort: (sort: Sort) => void }) {
  const { label, ascending, descending } = SORTS[sort.key]
  const choice = (text: string, checked: boolean, onClick: () => void) => (
    <button key={text} role="menuitemradio" aria-checked={checked} onClick={onClick}>
      <Check size={15} aria-hidden /> {text}
    </button>
  )
  return (
    <Popover
      className="button button-quiet"
      panelClassName="menu"
      label={`Sort: ${label}`}
      trigger={
        <>
          <ArrowDownUp size={15} aria-hidden /> {label}
        </>
      }
    >
      {() => (
        <>
          {(Object.keys(SORTS) as SortKey[]).map((key) =>
            choice(SORTS[key].label, key === sort.key, () =>
              onSort({ key, descending: key === sort.key ? sort.descending : SORTS[key].startsDescending }),
            ),
          )}
          {ascending && descending && (
            <>
              <hr />
              {choice(ascending, !sort.descending, () => onSort({ ...sort, descending: false }))}
              {choice(descending, sort.descending, () => onSort({ ...sort, descending: true }))}
            </>
          )}
        </>
      )}
    </Popover>
  )
}

interface FilterProps {
  all: Download[]
  filters: Filters
  onFilters: (filters: Filters) => void
}

function FilterButton({ all, filters, onFilters }: FilterProps) {
  const active = countFilters(filters)

  return (
    <Popover
      className="button button-quiet"
      panelClassName="filters"
      label={active ? `Filter, ${active} in use` : 'Filter'}
      trigger={
        <>
          <ListFilter size={15} aria-hidden /> Filter
          {active > 0 && <span className="badge">{active}</span>}
        </>
      }
    >
      {() => <FilterPanel all={all} filters={filters} onFilters={onFilters} />}
    </Popover>
  )
}

/** Only there while it is open, because it looks at every download. */
function FilterPanel({ all, filters, onFilters }: FilterProps) {
  const sites = new Map<string, { url: string; files: number }>()
  for (const { url } of all) {
    const { name } = siteOf(url)
    sites.set(name, { url, files: (sites.get(name)?.files ?? 0) + 1 })
  }
  const kinds = KINDS.filter((kind) => all.some((download) => download.kind === kind))
  const flip = <Item,>(list: Item[], item: Item): Item[] =>
    list.includes(item) ? list.filter((each) => each !== item) : [...list, item]

  return (
    <>
      <h3>Website</h3>
      <div className="filter-sites">
        {[...sites]
          .toSorted(([a, one], [b, other]) => other.files - one.files || a.localeCompare(b))
          .map(([name, { url, files }]) => (
            <button
              key={name}
              role="checkbox"
              aria-checked={filters.sites.includes(name)}
              onClick={() => onFilters({ ...filters, sites: flip(filters.sites, name) })}
            >
              <SiteIcon url={url} size={16} />
              <span>{name}</span>
              <span className="filter-count">{files}</span>
              <Check size={15} aria-hidden />
            </button>
          ))}
      </div>
      <h3>File type</h3>
      <div className="filter-kinds">
        {kinds.map((kind) => (
          <button
            key={kind}
            role="checkbox"
            aria-checked={filters.kinds.includes(kind)}
            onClick={() => onFilters({ ...filters, kinds: flip(filters.kinds, kind) })}
          >
            <KindIcon kind={kind} size={14} /> {VIEW_NAMES[kind]}
          </button>
        ))}
      </div>
      <div className="filter-row">
        <Choice
          label="Size"
          options={SIZES}
          value={filters.size}
          onChange={(size) => onFilters({ ...filters, size })}
        />
        <Choice
          label="Added"
          options={AGES}
          value={filters.age}
          onChange={(age) => onFilters({ ...filters, age })}
        />
      </div>
      <button
        className="button filter-reset"
        disabled={countFilters(filters) === 0}
        onClick={() => onFilters(NO_FILTERS)}
      >
        Clear filters
      </button>
    </>
  )
}

function Choice<Key extends string>(props: {
  label: string
  options: Record<Key, string>
  value: Key
  onChange: (value: Key) => void
}) {
  const choices = (Object.keys(props.options) as Key[]).map((value) => ({
    value,
    name: props.options[value],
  }))
  return (
    <div>
      {props.label}
      <Select label={props.label} value={props.value} choices={choices} onChange={props.onChange} />
    </div>
  )
}
