import { useState } from 'react'
import type { OwnLimit } from '../backend/types'
import { formatLimit } from '../lib/format'
import { t } from '../lib/lang'

export const MB = 1024 * 1024
/** Anything smaller would round down to 0, which means no limit. */
const SMALLEST = 0.01

/** Megabytes, as a person would write them. */
const toText = (limit: OwnLimit): string => (limit === null ? '' : String(+(limit / MB).toFixed(2)))

/** Empty is null, which follows the global limit. */
function toLimit(text: string): OwnLimit {
  const amount = Number(text)
  if (!text || Number.isNaN(amount)) return null
  return amount && Math.round(Math.max(SMALLEST, amount) * MB)
}

interface Props {
  value: OwnLimit
  globalLimit: number
  onChange: (value: OwnLimit) => void
}

/** Follows the global limit while it is empty. A number replaces that, and 0 means no limit. */
export function LimitField({ value, globalLimit, onChange }: Props) {
  return (
    <SpeedInput
      label={t('Speed limit')}
      placeholder={globalLimit ? t('Global limit') : t('Unlimited')}
      title={
        value === null
          ? globalLimit
            ? t(
                'Follows the global limit of {0}. Type a number to replace it, or 0 for no limit.',
                formatLimit(globalLimit),
              )
            : t('The global limit is off. Type a number to limit only this.')
          : t('Clear it to follow the global limit again.')
      }
      value={value}
      onChange={onChange}
    />
  )
}

interface InputProps {
  label: string
  placeholder?: string
  title?: string
  value: OwnLimit
  onChange: (value: OwnLimit) => void
}

/** A speed, with its unit at the end of the field. */
export function SpeedInput({ label, placeholder, title, value, onChange }: InputProps) {
  const [typed, setTyped] = useState(toText(value))
  // What is typed stays as it is, such as "0.", unless the value is another one now.
  const text = toLimit(typed) === value ? typed : toText(value)
  return (
    <label className="box speed-input" title={title}>
      <input
        type="text"
        inputMode="decimal"
        autoComplete="off"
        aria-label={t('{0} in megabytes per second', label)}
        placeholder={placeholder}
        value={text}
        onChange={(event) => {
          const next = event.target.value.trim().replace(',', '.')
          if (!/^\d{0,5}(\.\d{0,2})?$/.test(next)) return
          setTyped(next)
          onChange(toLimit(next))
        }}
      />
      {text && <span>{value === 0 ? t('No limit') : 'MB/s'}</span>}
    </label>
  )
}
