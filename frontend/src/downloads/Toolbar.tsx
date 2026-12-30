import { LayoutGrid, LayoutList, type LucideIcon } from 'lucide-react'
import type { Download, Layout } from '../backend/types'
import { Checkbox } from '../ui/Checkbox'
import { ViewSwitch } from '../ui/ViewSwitch'
import { countFilters, type Filters, NO_FILTERS, type Sort } from './arrange'
import { FilterButton } from './FilterButton'
import { SortButton } from './SortButton'
import {
  EverythingActions,
  SelectionActions,
  type EverythingProps,
  type SelectionProps,
} from './ToolbarActions'

interface Props extends EverythingProps, SelectionProps {
  /** Every download in this view, before the filters. */
  all: Download[]
  /** How many can be selected. Those in something that is closed cannot. */
  selectable: number
  filters: Filters
  sort: Sort
  layout: Layout
  onFilters: (filters: Filters) => void
  onSort: (sort: Sort) => void
  onLayout: (layout: Layout) => void
  onSelectAll: () => void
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
            <ViewSwitch label="View" views={LAYOUTS} value={props.layout} onChange={props.onLayout} />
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
