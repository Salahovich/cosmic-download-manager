import type { LucideIcon } from 'lucide-react'
import { useRef } from 'react'
import { useSlidingMark } from './useSlidingMark'

interface Props<Key extends string> {
  label: string
  views: Record<Key, { name: string; icon: LucideIcon }>
  value: Key
  onChange: (value: Key) => void
}

/** Two or more ways to show the same things, each with its icon. */
export function ViewSwitch<Key extends string>({ label, views, value, onChange }: Props<Key>) {
  const root = useRef<HTMLDivElement>(null)
  useSlidingMark(root, value)
  return (
    <div ref={root} className="view-switch" role="radiogroup" aria-label={label}>
      {(Object.keys(views) as Key[]).map((key) => {
        const { name, icon: Icon } = views[key]
        return (
          <button
            key={key}
            role="radio"
            className="icon-button"
            aria-label={name}
            title={name}
            aria-checked={key === value}
            onClick={() => onChange(key)}
          >
            <Icon size={16} />
          </button>
        )
      })}
    </div>
  )
}
