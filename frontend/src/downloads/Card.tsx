import { AlarmClock } from 'lucide-react'
import { memo, useRef } from 'react'
import { type ItemProps, MainAction, MoreActions } from './actions'
import type { Download } from '../backend/types'
import { Checkbox } from '../ui/Checkbox'
import { isBlocked, isChecking, mainStateOf } from '../lib/checking'
import { FileIcon } from '../icons/FileIcon'
import { formatAmount, formatBytes, formatSpeed, progressOf } from '../lib/format'
import { Ring } from './Progress'
import { arrivalStyle, clickOf, stateOf } from './Row'
import { SecurityMark } from './security'
import { SiteIcon } from '../icons/SiteIcon'
import { siteOf } from '../lib/sites'
import { useFinishMotion } from './useFinishMotion'
import { formatSoon, isSnoozed } from '../lib/waiting'
import { comma, isolate, say, t } from '../lib/lang'

function noteOf(download: Download): string {
  if (isSnoozed(download)) return formatSoon(download.startAt!)
  const progress = progressOf(download)
  if (download.status === 'finished') return formatAmount(download)
  if (progress === undefined) {
    return download.received
      ? `${stateOf(download)}${comma}${formatBytes(download.received)}`
      : stateOf(download)
  }
  const percent = isolate(`${Math.floor(progress * 100)}%`)
  if (download.status !== 'active') return `${stateOf(download)}${comma}${percent}`
  return download.speed && !download.step
    ? `${percent}${comma}${formatSpeed(download.speed)}`
    : stateOf(download)
}

/** One download as an icon. It is pale until the file is complete. */
export const Card = memo(function Card(props: ItemProps) {
  const { download, selected, grouped, arrival, onSelect } = props
  const { id, name, url, status, failure, security } = download
  const marked = isChecking(download) || (status === 'finished' && security && security.rating !== 'good')
  const item = useRef<HTMLLIElement>(null)
  // There is nothing to celebrate about a dangerous file.
  useFinishMotion(item, isBlocked(download) ? 'failed' : status)
  return (
    <li
      ref={item}
      className="card"
      data-id={id}
      data-status={status}
      data-selected={selected || undefined}
      data-grouped={grouped || undefined}
      data-arrival={arrival}
      style={arrivalStyle(arrival)}
    >
      <div className="card-main" onClick={clickOf(props)} title={failure ? say(failure.message) : name}>
        <Ring download={download}>
          <span className="card-icon" data-icon>
            <FileIcon
              name={name}
              kind={download.kind}
              torrent={download.torrent ?? download.inside}
              size={56}
            />
          </span>
        </Ring>
        <button className="card-name">{name}</button>
        <span className="card-note">
          {isSnoozed(download) ? (
            <AlarmClock size={12} aria-label={t('Snoozed')} />
          ) : (
            <SiteIcon url={url} size={12} />
          )}
          <span className="sr-only">{siteOf(url).name}</span>
          {marked ? <SecurityMark download={download} size={12} /> : <span>{noteOf(download)}</span>}
        </span>
      </div>
      <Checkbox label={t('Select {0}', name)} checked={selected} onChange={(range) => onSelect(id, range)} />
      <div className="card-actions">
        <MainAction id={id} name={name} state={mainStateOf(download)} />
        <MoreActions {...props} />
      </div>
    </li>
  )
})
