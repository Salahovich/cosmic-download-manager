import { Ellipsis, type LucideIcon } from 'lucide-react'
import { Popover } from './Popover'

export interface MenuItem {
  label: string
  icon: LucideIcon
  danger?: boolean
  onSelect: () => void
}

export function Menu({ label, items }: { label: string; items: MenuItem[] }) {
  return (
    <Popover
      trigger={<Ellipsis size={16} />}
      className="icon-button"
      panelClassName="menu"
      label={label}
      title="More"
    >
      {(close) =>
        items.map(({ label, icon: Icon, danger, onSelect }) => (
          <button
            key={label}
            data-danger={danger || undefined}
            onClick={() => {
              close()
              onSelect()
            }}
          >
            <Icon size={15} aria-hidden /> {label}
          </button>
        ))
      }
    </Popover>
  )
}
