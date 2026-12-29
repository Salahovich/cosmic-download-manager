import type { Quality, QualityId } from './backend/types'
import { COMMON, qualityName } from './quality'
import { Select } from './Select'

interface Props {
  choices?: Quality[]
  value: QualityId
  onChange: (value: QualityId) => void
}

export function QualitySelect({ choices = COMMON, value, onChange }: Props) {
  const ids = choices.map(({ id }) => id)
  // A quality that only some videos have, such as 540p, is not one of the common ones.
  if (!ids.includes(value)) ids.unshift(value)
  return (
    <Select
      label="Video quality"
      value={value}
      choices={ids.map((id) => ({ value: id, name: qualityName(id) }))}
      onChange={onChange}
    />
  )
}
