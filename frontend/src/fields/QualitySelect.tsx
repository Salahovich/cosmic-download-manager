import type { Quality, QualityId } from '../backend/types'
import { COMMON, qualityName, shortQualityName } from '../lib/quality'
import { Select } from '../ui/Select'
import { t } from '../lib/lang'

interface Props {
  choices?: Quality[]
  value: QualityId
  onChange: (value: QualityId) => void
}

/** All qualities in one row, because the small window has no room for a list. */
export function QualitySelect({ choices = COMMON, value, onChange }: Props) {
  const ids = choices.map(({ id }) => id)
  // A quality that only some videos have, such as 540p, is not one of the common ones.
  if (!ids.includes(value)) ids.unshift(value)
  return (
    <Select
      label={t('Video quality')}
      value={value}
      choices={ids.map((id) => ({ value: id, name: qualityName(id), short: shortQualityName(id) }))}
      onChange={onChange}
    />
  )
}
