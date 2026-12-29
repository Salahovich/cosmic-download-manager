import type { Quality, QualityId } from './backend/types'
import { COMMON, qualityName } from './quality'

interface Props {
  choices?: Quality[]
  value: QualityId
  onChange: (value: QualityId) => void
  className?: string
}

export function QualitySelect({ choices = COMMON, value, onChange, className }: Props) {
  // A quality that only some videos have, such as 540p, is not one of the common ones.
  const missing = !choices.some(({ id }) => id === value)
  return (
    <select
      className={className}
      aria-label="Video quality"
      title="Video quality"
      value={value}
      onChange={(event) => onChange(event.target.value)}
    >
      {missing && <option value={value}>{qualityName(value)}</option>}
      {choices.map(({ id }) => (
        <option key={id} value={id}>
          {qualityName(id)}
        </option>
      ))}
    </select>
  )
}
