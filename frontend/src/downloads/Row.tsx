import {
  AlarmClock,
  ArrowUp,
  CircleCheck,
  Fingerprint,
  Gauge,
  HardDrive,
  ListOrdered,
  MonitorPlay,
  Timer,
  Users,
  WifiOff,
  Zap,
} from 'lucide-react'
import { type CSSProperties, memo, type MouseEvent, useCallback, useRef, useState } from 'react'
import { type ItemProps, MainAction, MoreActions } from './actions'
import type { Download } from '../backend/types'
import { Checkbox } from '../ui/Checkbox'
import { isBlocked, isChecking, isComplete, mainStateOf } from '../lib/checking'
import { AgentIcon } from '../icons/AgentIcon'
import { FileIcon } from '../icons/FileIcon'
import {
  averageOf,
  formatAmount,
  formatDateTime,
  formatDuration,
  formatLimit,
  formatSpeed,
  timeLeftOf,
} from '../lib/format'
import { qualityName } from '../lib/quality'
import { Progress } from './Progress'
import { RowDetails } from './RowDetails'
import { SecurityMark } from './security'
import { SiteIcon } from '../icons/SiteIcon'
import { siteOf } from '../lib/sites'
import { useFinishMotion } from './useFinishMotion'
import { formatSoon, isSnoozed } from '../lib/waiting'

export function stateOf(download: Download): string {
  switch (download.status) {
    case 'active':
      if (download.step === 'joining') return 'Joining'
      if (download.step === 'looking') return 'Looking'
      if (download.step === 'unpacking') return 'Unpacking'
      if (isChecking(download)) return 'Download complete'
      if (download.step) return 'Preparing'
      if (download.speed) return formatSpeed(download.speed)
      return download.torrent && !download.torrent.peers ? 'Looking' : 'Connecting'
    case 'queued':
      if (isSnoozed(download)) return 'Snoozed'
      if (download.step === 'offline') return 'No internet'
      if (download.startAt) return 'Up next'
      return download.oneByOne ? 'In queue' : 'Waiting'
    case 'paused':
      return 'Paused'
    case 'failed':
      return 'Failed'
    case 'finished':
      return formatDateTime(download.finishedAt ?? download.addedAt)
  }
}

/** What goes under the state: when it starts, or how long it still takes. */
export const beneathOf = (download: Download): string =>
  isSnoozed(download)
    ? formatSoon(download.startAt!)
    : download.status === 'active'
      ? timeLeftOf(download) || lookingFor(download)
      : download.step === 'offline'
        ? 'Starts when it is back'
        : ''

/** A torrent begins with nobody. */
const lookingFor = ({ step, torrent, speed }: Download): string => {
  if (!torrent || speed) return ''
  if (step === 'looking') return 'For its files'
  return !step && !torrent.peers ? 'For people' : ''
}

/** The state, with an icon while it waits for a time or for its turn. */
export function StateLabel({ download }: { download: Download }) {
  const Icon = isSnoozed(download)
    ? AlarmClock
    : download.step === 'offline'
      ? WifiOff
      : isChecking(download)
        ? CircleCheck
        : download.status === 'queued' && download.oneByOne
          ? ListOrdered
          : undefined
  return (
    <span className="row-state">
      {Icon && <Icon size={14} aria-hidden />}
      {stateOf(download)}
    </span>
  )
}

export const arrivalStyle = (arrival: number | undefined): CSSProperties | undefined =>
  arrival === undefined ? undefined : ({ '--arrival': Math.min(arrival, 10) } as CSSProperties)

/** A click opens it, and with Ctrl or Shift it selects. */
export const clickOf =
  ({ download: { id }, onSelect, onToggle }: ItemProps) =>
  (event: MouseEvent): void => {
    // Why a file is good or bad opens on its own.
    if ((event.target as Element).closest('.security[data-rating]')) return
    if (event.shiftKey || event.ctrlKey || event.metaKey) onSelect(id, event.shiftKey)
    else onToggle(id)
  }

/** One download in the list. What is under its name lines up with all other rows. */
export const Row = memo(function Row(props: ItemProps) {
  const { download, open, selected, grouped, arrival, onToggle, onSelect } = props
  const { id, name, status, failure, speedLimit, quality, verdict, torrent, agent } = download
  const finished = status === 'finished'
  const item = useRef<HTMLLIElement>(null)
  // There is nothing to celebrate about a dangerous file.
  useFinishMotion(item, isBlocked(download) ? 'failed' : status)
  // The details stay until they are covered.
  const [detailed, setDetailed] = useState(open)
  if (open && !detailed) setDetailed(true)
  const forget = useCallback(() => setDetailed(false), [])
  const beneath = beneathOf(download)
  const site = siteOf(download.url).name
  const amount = formatAmount(download)
  const complete = isComplete(download)
  const average = complete ? averageOf(download) : 0
  const showsQuality = quality && quality !== 'best'
  const showsLimit = speedLimit !== null && !finished

  return (
    <li
      ref={item}
      className="row"
      data-id={id}
      data-status={status}
      data-complete={complete || undefined}
      data-open={open || undefined}
      data-selected={selected || undefined}
      data-grouped={grouped || undefined}
      data-arrival={arrival}
      style={arrivalStyle(arrival)}
    >
      <div className="row-head">
        <Checkbox label={`Select ${name}`} checked={selected} onChange={(range) => onSelect(id, range)} />
        {/* All of it can be clicked. For the keyboard, the name is the button. */}
        <div className="row-main" onClick={clickOf(props)}>
          <span className="row-icon" data-icon>
            <FileIcon name={name} kind={download.kind} torrent={torrent ?? download.inside} size={38} />
          </span>
          <span className="row-title">
            <button className="row-name" aria-expanded={open} title={name}>
              {name}
            </button>
            <span className="row-meta">
              <span className="row-site" title={site}>
                <SiteIcon url={download.url} size={14} />
                <span>{site}</span>
              </span>
              <span className="row-size">
                {amount && <HardDrive size={13} aria-hidden />}
                {amount}
              </span>
              {agent && (
                <span title={`${agent} asked for it`}>
                  <AgentIcon name={agent} size={13} />
                  {agent}
                </span>
              )}
              {verdict && (
                <span className="row-verdict" data-verdict={verdict}>
                  <Fingerprint size={13} aria-hidden />
                  {verdict === 'matches' ? 'Checksum fits' : 'Wrong checksum'}
                </span>
              )}
              {torrent && status === 'active' && torrent.peers > 0 && (
                <span title={`${torrent.peers} connected, ${torrent.seeds} of them have everything`}>
                  <Users size={13} aria-hidden />
                  {torrent.peers === 1 ? '1 person' : `${torrent.peers} people`}
                </span>
              )}
              {torrent && (torrent.sharing || torrent.uploadSpeed > 0) && (
                <span title="What others get from you">
                  <ArrowUp size={13} aria-hidden />
                  {torrent.uploadSpeed ? formatSpeed(torrent.uploadSpeed) : 'Sharing'}
                </span>
              )}
              {average > 0 && (
                <>
                  <span title="Average speed">
                    <Zap size={13} aria-hidden />
                    {formatSpeed(average)}
                  </span>
                  <span title="How long it took">
                    <Timer size={13} aria-hidden />
                    {formatDuration(download.seconds)}
                  </span>
                </>
              )}
              {showsQuality && (
                <span title="Quality">
                  <MonitorPlay size={13} aria-hidden />
                  {qualityName(quality)}
                </span>
              )}
              {showsLimit && (
                <span title="This download has its own speed limit">
                  <Gauge size={13} aria-hidden />
                  {speedLimit ? `Max ${formatLimit(speedLimit)}` : 'No limit'}
                </span>
              )}
            </span>
          </span>
          <span className="row-side">
            <StateLabel download={download} />
            {/* Its own place, so that the speed and the time keep theirs. */}
            {complete ? (
              <SecurityMark download={download} />
            ) : (
              beneath && <span className="row-left">{beneath}</span>
            )}
          </span>
        </div>
        <div className="row-actions">
          <MainAction id={id} name={name} state={mainStateOf(download)} />
          <MoreActions {...props} />
        </div>
      </div>
      {!finished && <Progress download={download} onClick={() => onToggle(id)} />}
      {failure && (
        <p className="row-failure">
          {failure.message} <span>{failure.advice}</span>
        </p>
      )}
      {detailed && <RowDetails download={download} open={open} onGone={forget} />}
    </li>
  )
})
