import { ArrowDownUp, Check } from 'lucide-react'
import { Popover } from '../ui/Popover'
import { type Sort, type SortKey, SORTS } from './arrange'
import { t } from '../lib/lang'

export function SortButton({ sort, onSort }: { sort: Sort; onSort: (sort: Sort) => void }) {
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
      label={t('Sort: {0}', label)}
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
