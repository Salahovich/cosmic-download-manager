import { useState } from 'react'
import type { OwnLimit } from './backend/types'
import { formatLimit } from './format'

const MB = 1024 * 1024
/** Anything smaller would round down to 0, which means no limit. */
export const SMALLEST = 0.01

interface Props {
  /** Undefined when several downloads have different limits. */
  value: OwnLimit | undefined
  globalLimit: number
  onChange: (value: OwnLimit) => void
  className?: string
}

/** Chooses between the global limit, no limit, and a limit for one download. */
export function LimitField({ value, globalLimit, onChange, className }: Props) {
  const [text, setText] = useState(value ? String(value / MB) : '5')
  const mode = value === undefined ? 'mixed' : value === null ? 'global' : value === 0 ? 'none' : 'own'
  const bytes = (amount: string): number => Math.round((Number(amount) || 1) * MB)

  return (
    <div className="limit">
      <select
        className={className}
        aria-label="Speed limit"
        title="Speed limit"
        value={mode}
        onChange={({ target }) =>
          onChange(target.value === 'global' ? null : target.value === 'none' ? 0 : bytes(text))
        }
      >
        {mode === 'mixed' && (
          <option value="mixed" disabled>
            Different limits
          </option>
        )}
        <option value="global">
          {globalLimit ? `Global limit, ${formatLimit(globalLimit)}` : 'Global limit, off'}
        </option>
        <option value="none">No limit</option>
        <option value="own">Own limit</option>
      </select>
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
