import type { Quality, QualityId } from './backend/types'
import { COMMON, qualityName } from './quality'

interface Props {
  choices?: Quality[]
  /** Undefined when several downloads have different qualities. */
  value: QualityId | undefined
  onChange: (value: QualityId) => void
  className?: string
}

export function QualitySelect({ choices = COMMON, value, onChange, className }: Props) {
  // A quality that only some videos have, such as 540p, is not one of the common ones.
  const missing = value !== undefined && !choices.some(({ id }) => id === value)
  return (
    <select
      className={className}
      aria-label="Video quality"
      title="Video quality"
      value={value ?? 'mixed'}
      onChange={(event) => onChange(event.target.value)}
    >
      {value === undefined && (
        <option value="mixed" disabled>
          Different qualities
        </option>
      )}
      {missing && <option value={value}>{qualityName(value)}</option>}
      {choices.map(({ id }) => (
        <option key={id} value={id}>
          {qualityName(id)}
        </option>
      ))}
    </select>
  )
}
