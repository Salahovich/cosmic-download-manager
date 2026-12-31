import { type ReactNode, useRef } from 'react'
import type { Download, Settings, ToolsStatus } from '../backend/types'
import { useSlidingMark } from '../ui/useSlidingMark'

export interface SectionProps {
  settings: Settings
  tools: ToolsStatus
  downloads: Download[]
  save: (changes: Partial<Settings>) => void
}

export function Setting({
  title,
  note,
  children,
}: {
  title: string
  note?: ReactNode
  children?: ReactNode
}) {
  return (
    <div className="setting">
      <div>
        <h3>{title}</h3>
        {note && <p>{note}</p>}
      </div>
      {children}
    </div>
  )
}

export function Switch(props: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <input
      type="checkbox"
      role="switch"
      className="switch"
      aria-label={props.label}
      checked={props.checked}
      onChange={(event) => props.onChange(event.target.checked)}
    />
  )
}

export function Segments<Key extends string>(props: {
  label: string
  options: Record<Key, string>
  value: Key
  onChange: (value: Key) => void
}) {
  const root = useRef<HTMLDivElement>(null)
  useSlidingMark(root, props.value)
  return (
    <div ref={root} className="segments" role="radiogroup" aria-label={props.label}>
      {(Object.keys(props.options) as Key[]).map((key) => (
        <button
          key={key}
          type="button"
          role="radio"
          aria-checked={props.value === key}
          onClick={() => props.value !== key && props.onChange(key)}
        >
          {props.options[key]}
        </button>
      ))}
    </div>
  )
}
