import { Check, ExternalLink, FolderOpen, Pause, Play, RotateCw, Trash2, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { backend } from '../backend'
import type { Download } from '../backend/types'
import { Bar } from '../downloads/Progress'
import { beneathOf, StateLabel } from '../downloads/Row'
import { SecurityMark } from '../downloads/security'
import { FileIcon } from '../icons/FileIcon'
import { SiteIcon } from '../icons/SiteIcon'
import { isBlocked, isChecking, isComplete } from '../lib/checking'
import { averageOf, folderName, formatAmount, formatDuration, formatSpeed, progressOf } from '../lib/format'
import { siteOf } from '../lib/sites'
import { isSnoozed } from '../lib/waiting'
import { run } from '../ui/run'
import { close } from './window'
import { say, t } from '../lib/lang'

/** The states after that: on its way, waiting, failed, or finished. */
export function Running({ download, first }: { download: Download; first: boolean }) {
  const { name, status, failure, folder } = download
  const checking = isChecking(download)
  const complete = isComplete(download)
  const blocked = complete && isBlocked(download)
  const ids = [download.id]
  /** The person wants to throw it away, and has to say so twice. */
  const [asking, setAsking] = useState(false)
  // The question is about the state it was asked in, and a check changes nothing about it.
  const about = complete ? 'finished' : status
  useEffect(() => setAsking(false), [about])

  const snoozed = isSnoozed(download)
  const beneath = beneathOf(download)
  const average = averageOf(download)
  // Before the first byte nobody knows the size, which is not the same as a file without one.
  const progress = progressOf(download) ?? (download.received > 0 ? undefined : 0)

  return (
    <div className="small-body" data-first={first || undefined}>
      <div className="add-one">
        <span className="add-icon small-icon">
          <FileIcon
            name={name}
            kind={download.kind}
            torrent={download.torrent ?? download.inside}
            size={52}
          />
          {blocked ? (
            <X className="small-check" data-bad size={18} strokeWidth={3} aria-hidden />
          ) : (
            complete && <Check className="small-check" size={18} strokeWidth={3} aria-hidden />
          )}
        </span>
        <h3 title={name}>{name}</h3>
        <p className="add-facts">
          <span title={download.url}>
            <SiteIcon url={download.url} size={14} />
            {siteOf(download.url).name}
          </span>
        </p>
        {complete ? (
          <span className="add-size">{formatAmount(download)}</span>
        ) : (
          <div className="small-side" data-status={status}>
            <StateLabel download={download} />
            {beneath && <span>{beneath}</span>}
          </div>
        )}
      </div>
      {complete ? (
        <div key="finished" className="small-middle" role="status">
          <p>
            {average > 0
              ? t('Done in {0}, at {1}', formatDuration(download.seconds), formatSpeed(average))
              : t('Your file is ready')}
          </p>
          <div className="small-place">
            <SecurityMark download={download} size={14} />
            <span title={folder}>{folderName(folder)}</span>
          </div>
        </div>
      ) : failure ? (
        <div key="failed" className="small-middle" role="alert">
          <p className="small-problem">
            {say(failure.message)} <span>{say(failure.advice)}</span>
          </p>
        </div>
      ) : (
        <div key="running" className="small-middle">
          <p className="small-amount">
            {progress !== undefined && <strong>{Math.floor(progress * 100)}%</strong>}
            <span>{formatAmount(download)}</span>
          </p>
          <Bar label={t('Progress of {0}', name)} progress={progress} active={status === 'active'} />
        </div>
      )}
      {asking ? (
        <div className="small-actions">
          <p>{complete ? t('Delete this file?') : t('Stop and delete this download?')}</p>
          <button className="button" autoFocus onClick={() => setAsking(false)}>
            {t('Keep')}
          </button>
          <button
            className="button button-danger"
            onClick={() =>
              void run(() => backend.remove(ids, { deleteFiles: true })).then((worked) => worked && close())
            }
          >
            {t('Delete')}
          </button>
        </div>
      ) : (
        <div className="small-actions">
          <button className="button button-red" onClick={() => setAsking(true)}>
            <Trash2 size={15} /> {t('Delete')}
          </button>
          <span className="small-space" />
          {complete ? (
            <>
              <button className="button" onClick={() => void run(() => backend.showInFolder(download.id))}>
                <FolderOpen size={15} /> {t('Show in folder')}
              </button>
              {!blocked && (
                <button
                  className="button button-primary"
                  disabled={checking}
                  onClick={() =>
                    void run(() => backend.open(download.id)).then((worked) => worked && close())
                  }
                >
                  <ExternalLink size={15} /> {t('Open')}
                </button>
              )}
            </>
          ) : status === 'active' || status === 'queued' ? (
            <>
              <button className="button" onClick={() => void run(() => backend.pause(ids))}>
                <Pause size={15} /> {t('Pause')}
              </button>
              {(snoozed || (status === 'queued' && download.oneByOne)) && (
                <button
                  className="button button-primary"
                  onClick={() => void run(() => backend.startNow(ids))}
                >
                  <Play size={15} /> {t('Start now')}
                </button>
              )}
            </>
          ) : (
            <button className="button button-primary" onClick={() => void run(() => backend.resume(ids))}>
              {status === 'failed' ? <RotateCw size={15} /> : <Play size={15} />}
              {status === 'failed' ? t('Try again') : t('Resume')}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
