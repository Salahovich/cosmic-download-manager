import { FolderOpen, Gauge, Link, Pause, Pencil, Play, RotateCw, Trash2, X } from 'lucide-react'
import { type CSSProperties, memo, type MouseEvent } from 'react'
import type { Run } from './App'
import { backend } from './backend'
import type { Download } from './backend/types'
import { Checkbox } from './Checkbox'
import { Connections } from './Connections'
import { FileIcon } from './FileIcon'
import { formatBytes, formatLimit, formatSpeed, formatWhen, timeLeftOf } from './format'
import { Menu, type MenuItem } from './Menu'
import { qualityName } from './quality'
import { Progress } from './Progress'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'

interface Props {
  download: Download
  open: boolean
  selected: boolean
  /** Its place among the downloads that were just added. */
  arrival?: number
  onToggle: (id: string) => void
  onSelect: (id: string, range: boolean) => void
  onEdit: (download: Download) => void
  onRemove: (download: Download, deleteFile: boolean) => void
  run: Run
}

function amountOf(download: Download): string {
  const { size, received, status } = download
  if (status === 'finished') return formatBytes(size ?? received)
  if (!size) return received ? `${formatBytes(received)} so far` : ''
  if (!received) return formatBytes(size)
  return `${formatBytes(received)} of ${formatBytes(size)}`
}

function stateOf(download: Download): string {
  switch (download.status) {
    case 'active':
      if (download.step) return download.step === 'joining' ? 'Joining' : 'Preparing'
      return download.speed ? formatSpeed(download.speed) : 'Connecting'
    case 'queued':
      return 'Waiting'
    case 'paused':
      return 'Paused'
    case 'failed':
      return 'Failed'
    case 'finished':
      return formatWhen(download.finishedAt ?? download.addedAt)
  }
}

export const Row = memo(function Row(props: Props) {
  const { download, open, selected, arrival, onToggle, onSelect, onEdit, onRemove, run } = props
  const { id, name, status, failure, speedLimit, quality } = download
  const finished = status === 'finished'
  const amount = amountOf(download)
  const timeLeft = status === 'active' ? timeLeftOf(download) : ''

  const click = (event: MouseEvent): void => {
    if (event.shiftKey || event.ctrlKey || event.metaKey) onSelect(id, event.shiftKey)
    else onToggle(id)
  }

  const menu: MenuItem[] = [
    ...(finished
      ? [{ label: 'Show in folder', icon: FolderOpen, onSelect: () => run(() => backend.showInFolder(id)) }]
      : []),
    { label: 'Edit', icon: Pencil, onSelect: () => onEdit(download) },
    {
      label: 'Copy link',
      icon: Link,
      onSelect: () => run(() => navigator.clipboard.writeText(download.url)),
    },
    finished
      ? { label: 'Remove from list', icon: X, onSelect: () => onRemove(download, false) }
      : { label: 'Cancel download', icon: X, danger: true, onSelect: () => onRemove(download, true) },
    ...(finished
      ? [{ label: 'Delete file', icon: Trash2, danger: true, onSelect: () => onRemove(download, true) }]
      : []),
  ]

  return (
    <li
      className="row"
      data-id={id}
      data-status={status}
      data-open={open || undefined}
      data-selected={selected || undefined}
      data-arrival={arrival}
      style={arrival === undefined ? undefined : ({ '--arrival': Math.min(arrival, 10) } as CSSProperties)}
    >
      <div className="row-head">
        <Checkbox label={`Select ${name}`} checked={selected} onChange={(range) => onSelect(id, range)} />
        <button className="row-main" aria-expanded={open} onClick={click}>
          <span className="row-icon">
            <FileIcon name={name} kind={download.kind} size={38} />
          </span>
          <span className="row-name" title={name}>
            {name}
          </span>
          <span className="row-state">{stateOf(download)}</span>
          <span className="row-meta">
            {amount && <span>{amount}</span>}
            <span className="row-site">
              <SiteIcon url={download.url} size={13} />
              <span>{siteOf(download.url).name}</span>
            </span>
            {quality && quality !== 'best' && <span className="row-quality">{qualityName(quality)}</span>}
            {speedLimit !== null && !finished && (
              <span className="row-limit" title="This download has its own speed limit">
                <Gauge size={13} aria-hidden />
                {speedLimit ? `Max ${formatLimit(speedLimit)}` : 'No limit'}
              </span>
            )}
          </span>
          <span className="row-left">{timeLeft}</span>
        </button>
        <div className="row-actions">
          {(status === 'active' || status === 'queued') && (
            <button
              className="icon-button"
              aria-label={`Pause ${name}`}
              title="Pause"
              onClick={() => run(() => backend.pause([id]))}
            >
              <Pause size={16} />
            </button>
          )}
          {status === 'paused' && (
            <button
              className="icon-button"
              aria-label={`Resume ${name}`}
              title="Resume"
              onClick={() => run(() => backend.resume([id]))}
            >
              <Play size={16} />
            </button>
          )}
          {status === 'failed' && (
            <button
              className="icon-button"
              aria-label={`Try ${name} again`}
              title="Try again"
              onClick={() => run(() => backend.resume([id]))}
            >
              <RotateCw size={16} />
            </button>
          )}
          {finished && (
            <button className="text-button" onClick={() => run(() => backend.open(id))}>
              Open
            </button>
          )}
          <Menu label={`More for ${name}`} items={menu} />
        </div>
      </div>
      {!finished && <Progress download={download} onClick={() => onToggle(id)} />}
      {failure && (
        <p className="row-failure">
          {failure.message} <span>{failure.advice}</span>
        </p>
      )}
      {open && <Connections download={download} />}
    </li>
  )
})
