import { AlarmClock } from 'lucide-react'
import { type ItemProps, MainAction } from './actions'
import type { Download } from './backend/types'
import { Details } from './Connections'
import { Dialog } from './Dialog'
import { FileIcon } from './FileIcon'
import { averageOf, formatAmount, formatDuration, formatSpeed } from './format'
import { Progress } from './Progress'
import { stateOf } from './Row'
import { formatSoon, isSnoozed } from './waiting'

interface Props {
  download: Download
  run: ItemProps['run']
  onClose: () => void
}

/** What a row shows when it opens, for the view with cards. */
export function DetailsDialog({ download, run, onClose }: Props) {
  const { id, name, kind, status, failure } = download
  const snoozed = isSnoozed(download)
  const average = status === 'finished' ? averageOf(download) : 0
  return (
    <Dialog title="Details" className="dialog-details" onClose={onClose}>
      {() => (
        <div data-status={status} className="card-details">
          <div className="add-one">
            <span className="add-icon">
              <FileIcon name={name} kind={kind} torrent={download.torrent ?? download.inside} size={52} />
            </span>
            <h3 title={name}>{name}</h3>
            <p className="add-facts">
              <span>
                {snoozed && <AlarmClock size={14} aria-hidden />}
                {snoozed ? `Starts ${formatSoon(download.startAt!)}` : stateOf(download)}
              </span>
              <span>{formatAmount(download)}</span>
              {average > 0 && (
                <span>
                  {formatDuration(download.seconds)} at {formatSpeed(average)}
                </span>
              )}
            </p>
            <MainAction id={id} name={name} status={status} snoozed={snoozed} run={run} />
          </div>
          {status !== 'finished' && <Progress download={download} />}
          {failure && (
            <p className="row-failure">
              {failure.message} <span>{failure.advice}</span>
            </p>
          )}
          <Details download={download} />
        </div>
      )}
    </Dialog>
  )
}
