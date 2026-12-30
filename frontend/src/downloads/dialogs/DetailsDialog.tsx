import { AlarmClock } from 'lucide-react'
import { MainAction } from '../actions'
import type { Download } from '../../backend/types'
import { mainStateOf } from '../../lib/checking'
import { Details } from '../Details'
import { Dialog } from '../../ui/Dialog'
import { FileIcon } from '../../icons/FileIcon'
import { averageOf, formatAmount, formatDuration, formatSpeed } from '../../lib/format'
import { Progress } from '../Progress'
import { stateOf } from '../Row'
import { SecurityMark } from '../security'
import { formatSoon, isSnoozed } from '../../lib/waiting'
import { say, t } from '../../lib/lang'

interface Props {
  download: Download
  onClose: () => void
}

/** What a row shows when it opens, for the view with cards. */
export function DetailsDialog({ download, onClose }: Props) {
  const { id, name, kind, status, failure } = download
  const snoozed = isSnoozed(download)
  const average = status === 'finished' ? averageOf(download) : 0
  return (
    <Dialog title={t('Details')} className="dialog-details" onClose={onClose}>
      {() => (
        <div data-status={status} className="card-details">
          <div className="add-one">
            <span className="add-icon">
              <FileIcon name={name} kind={kind} torrent={download.torrent ?? download.inside} size={52} />
            </span>
            <h3 title={name}>{name}</h3>
            <div className="add-facts">
              <span>
                {snoozed && <AlarmClock size={14} aria-hidden />}
                {snoozed ? t('Starts {0}', formatSoon(download.startAt!)) : stateOf(download)}
              </span>
              <span>{formatAmount(download)}</span>
              <SecurityMark download={download} size={14} />
              {average > 0 && (
                <span>{t('{0} at {1}', formatDuration(download.seconds), formatSpeed(average))}</span>
              )}
            </div>
            <MainAction id={id} name={name} state={mainStateOf(download)} />
          </div>
          {status !== 'finished' && <Progress download={download} />}
          {failure && (
            <p className="row-failure">
              {say(failure.message)} <span>{say(failure.advice)}</span>
            </p>
          )}
          <Details download={download} />
        </div>
      )}
    </Dialog>
  )
}
