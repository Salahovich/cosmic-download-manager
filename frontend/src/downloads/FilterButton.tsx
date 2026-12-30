import { Check, ListFilter } from 'lucide-react'
import type { Download } from '../backend/types'
import { AgentIcon } from '../icons/AgentIcon'
import { KindIcon } from '../icons/KindIcon'
import { SiteIcon } from '../icons/SiteIcon'
import { siteOf } from '../lib/sites'
import { KINDS, VIEW_NAMES } from '../lib/views'
import { Popover } from '../ui/Popover'
import { Select } from '../ui/Select'
import { AGES, countFilters, type Filters, NO_FILTERS, SIZES } from './arrange'
import { t } from '../lib/lang'

interface FilterProps {
  all: Download[]
  filters: Filters
  onFilters: (filters: Filters) => void
}

export function FilterButton({ all, filters, onFilters }: FilterProps) {
  const active = countFilters(filters)

  return (
    <Popover
      className="button button-quiet"
      panelClassName="filters"
      label={active ? t('Filter, {0} in use', active) : t('Filter')}
      trigger={
        <>
          <ListFilter size={15} aria-hidden /> {t('Filter')}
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
  const agents = [...new Set(all.flatMap(({ agent }) => agent ?? []))].toSorted()
  const flip = <Item,>(list: Item[], item: Item): Item[] =>
    list.includes(item) ? list.filter((each) => each !== item) : [...list, item]

  return (
    <>
      <h3>{t('Website')}</h3>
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
      <h3>{t('File type')}</h3>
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
      {agents.length > 0 && (
        <>
          <h3>{t('Asked for by')}</h3>
          <div className="filter-kinds">
            {agents.map((agent) => (
              <button
                key={agent}
                role="checkbox"
                aria-checked={filters.agents.includes(agent)}
                onClick={() => onFilters({ ...filters, agents: flip(filters.agents, agent) })}
              >
                <AgentIcon name={agent} size={14} /> {agent}
              </button>
            ))}
          </div>
        </>
      )}
      <div className="filter-row">
        <Choice
          label={t('Size')}
          options={SIZES}
          value={filters.size}
          onChange={(size) => onFilters({ ...filters, size })}
        />
        <Choice
          label={t('Added')}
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
        {t('Clear filters')}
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
