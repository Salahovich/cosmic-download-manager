import { type CSSProperties, memo } from 'react'
import { type ItemProps, MainAction, MoreActions } from './actions'
import type { Download } from './backend/types'
import { Checkbox } from './Checkbox'
import { FileIcon } from './FileIcon'
import { formatAmount, formatBytes, formatSpeed, progressOf } from './format'
import { Ring } from './Progress'
import { arrivalStyle, clickOf, stateOf } from './Row'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'

function noteOf(download: Download): string {
  const progress = progressOf(download)
  if (download.status === 'finished') return formatAmount(download)
  if (progress === undefined) {
    return download.received ? `${stateOf(download)}, ${formatBytes(download.received)}` : stateOf(download)
  }
  const percent = `${Math.floor(progress * 100)}%`
  if (download.status !== 'active') return `${stateOf(download)}, ${percent}`
  return download.speed && !download.step ? `${percent}, ${formatSpeed(download.speed)}` : stateOf(download)
}

/** One download as an icon. Its colours come in as the file does. */
export const Card = memo(function Card(props: ItemProps) {
  const { download, selected, grouped, arrival, onSelect } = props
  const { id, name, url, status, failure } = download
  // In steps of 5%, because each one draws the icon again.
  const shown = Math.round((progressOf(download) ?? 0.4) * 20) / 20
  return (
    <li
      className="card"
      data-id={id}
      data-status={status}
      data-selected={selected || undefined}
      data-grouped={grouped || undefined}
      data-arrival={arrival}
      style={arrivalStyle(arrival)}
    >
      <button className="card-main" onClick={clickOf(props)} title={failure ? failure.message : name}>
        <Ring download={download}>
          <span className="card-icon" style={{ '--shown': shown } as CSSProperties}>
            <FileIcon name={name} kind={download.kind} size={56} />
          </span>
        </Ring>
        <span className="card-name">{name}</span>
        <span className="card-note">
          <SiteIcon url={url} size={12} />
          <span className="sr-only">{siteOf(url).name}</span>
          <span>{noteOf(download)}</span>
        </span>
      </button>
      <Checkbox label={`Select ${name}`} checked={selected} onChange={(range) => onSelect(id, range)} />
      <div className="card-actions">
        <MainAction id={id} name={name} status={status} run={props.run} />
        <MoreActions {...props} />
      </div>
    </li>
  )
})
