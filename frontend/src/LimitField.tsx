import { useState } from 'react'
import type { OwnLimit } from './backend/types'
import { formatLimit } from './format'
import { Select } from './Select'

const MB = 1024 * 1024
/** Anything smaller would round down to 0, which means no limit. */
export const SMALLEST = 0.01

interface Props {
  value: OwnLimit
  globalLimit: number
  onChange: (value: OwnLimit) => void
}

/** Chooses between the global limit, no limit, and a limit for one download. */
export function LimitField({ value, globalLimit, onChange }: Props) {
  const [text, setText] = useState(value ? String(value / MB) : '5')
  const mode = value === null ? 'global' : value === 0 ? 'none' : 'own'
  const bytes = (amount: string): number => Math.round((Number(amount) || 1) * MB)

  return (
    <div className="limit">
      <Select
        label="Speed limit"
        value={mode}
        choices={[
          { value: 'global', name: globalLimit ? `Global, ${formatLimit(globalLimit)}` : 'Global, off' },
          { value: 'none', name: 'No limit' },
          { value: 'own', name: 'Own limit' },
        ]}
        onChange={(next) => onChange(next === 'global' ? null : next === 'none' ? 0 : bytes(text))}
      />
      {mode === 'own' && (
        <SpeedInput
          label="Own speed limit"
          text={text}
          onText={(next) => {
            setText(next)
            if (Number(next) >= SMALLEST) onChange(bytes(next))
          }}
        />
      )}
    </div>
  )
}

export function SpeedInput(props: { label: string; text: string; onText: (text: string) => void }) {
  return (
    <label className="speed-input">
      <input
        type="number"
        aria-label={`${props.label} in megabytes per second`}
        min={SMALLEST}
        required
        step="any"
        value={props.text}
        onChange={(event) => props.onText(event.target.value)}
      />
      MB/s
    </label>
  )
}
