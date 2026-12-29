import {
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
  Trash2,
  X,
} from 'lucide-react'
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
import type { Download, Layout } from './backend/types'
import { Checkbox } from './Checkbox'
import { KindIcon } from './KindIcon'
import { Popover } from './Popover'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'
import { KINDS, VIEW_NAMES } from './views'

interface Props {
  /** Every download in this view, before the filters. */
  all: Download[]
  /** How many are left after the search and the filters. */
  shown: number
  selected: Download[]
  filters: Filters
  sort: Sort
  layout: Layout
  onFilters: (filters: Filters) => void
  onSort: (sort: Sort) => void
  onLayout: (layout: Layout) => void
  onSelectAll: () => void
  onClear: () => void
  onEdit: (downloads: Download[]) => void
  onGroup: (downloads: Download[]) => void
  onRemove: (downloads: Download[]) => void
  run: Run
}

/** Above the list: what to show and in which order, or what to do with the selected rows. */
export function Toolbar(props: Props) {
  const { all, shown, selected, filters, sort, onSelectAll, onClear } = props
  const everything = selected.length === shown && shown > 0
  return (
    <div className="toolbar" role="toolbar" aria-label="Downloads">
      <Checkbox
        label={everything ? 'Clear selection' : 'Select all'}
        checked={everything}
        mixed={selected.length > 0 && !everything}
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
  return (
    <div className="layouts" role="radiogroup" aria-label="View">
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

function SelectionActions({ selected, onClear, onEdit, onGroup, onRemove, run }: Props) {
  const ids = (statuses: Download['status'][]): string[] =>
    selected.filter((download) => statuses.includes(download.status)).map((download) => download.id)
  const running = ids(['active', 'queued'])
  const stopped = ids(['paused', 'failed'])
  const unfinished = selected.filter(({ status }) => status !== 'finished')

  const action = (label: string, Icon: LucideIcon, onClick: () => void, danger = false) => (
    <button
      className={`button button-quiet${danger ? ' button-quiet-danger' : ''}`}
      title={label}
      aria-label={label}
      onClick={onClick}
    >
      <Icon size={15} aria-hidden /> <span className="button-label">{label}</span>
    </button>
  )

  return (
    <>
      <span className="toolbar-count toolbar-selected" aria-live="polite">
        {selected.length} selected
      </span>
      {running.length > 0 && action('Pause', Pause, () => run(() => backend.pause(running)))}
      {stopped.length > 0 && action('Resume', Play, () => run(() => backend.resume(stopped)))}
      {unfinished.length > 1 && action('Group', GroupIcon, () => onGroup(unfinished))}
      {action('Edit', Pencil, () => onEdit(selected))}
      {action('Copy links', Link, () =>
        run(() => navigator.clipboard.writeText(selected.map((download) => download.url).join('\n'))),
      )}
      {action('Remove', Trash2, () => onRemove(selected), true)}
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
        <label>
          Size
          <Choice options={SIZES} value={filters.size} onChange={(size) => onFilters({ ...filters, size })} />
        </label>
        <label>
          Added
          <Choice options={AGES} value={filters.age} onChange={(age) => onFilters({ ...filters, age })} />
        </label>
      </div>
    </>
  )
}

function Choice<Key extends string>(props: {
  options: Record<Key, string>
  value: Key
  onChange: (value: Key) => void
}) {
  return (
    <select value={props.value} onChange={(event) => props.onChange(event.target.value as Key)}>
      {(Object.keys(props.options) as Key[]).map((key) => (
        <option key={key} value={key}>
          {props.options[key]}
        </option>
      ))}
    </select>
  )
}
