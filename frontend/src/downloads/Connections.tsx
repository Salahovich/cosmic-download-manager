import type { Download } from '../backend/types'
import { CommonFacts, Figure, SpeedFigures } from './facts'
import { archiveName, hostOf } from '../lib/links'
import { Parts } from './Parts'
import { isDone } from '../lib/shift'
import { t } from '../lib/lang'

/** Everything about one download that only the curious want to know. */
export function Connections({ download }: { download: Download }) {
  // Files from an archive are far apart, so most of their parts wait for a connection.
  const busy = download.parts
    .filter((part) => !isDone(part) && (!download.inside || part.speed > 0))
    .toSorted((a, b) => a.start - b.start)
  const active = download.status === 'active'
  return (
    <div className="details">
      {download.status !== 'finished' && download.parts.length > 0 && (
        <Parts download={download} busy={busy} />
      )}
      {download.inside && (
        <p className="note">
          {t(
            '{0} of {1} files in the {2} file on {3}. Only their part of it is downloaded.',
            download.inside.files,
            download.inside.all,
            archiveName(download.inside.format),
            hostOf(download.url),
          )}
        </p>
      )}
      {!download.resumable && download.status !== 'finished' && (
        <p className="note">
          {t(
            '{0} sends this file as one stream, so it uses one connection and starts again from the beginning if you pause it.',
            hostOf(download.url),
          )}
        </p>
      )}
      {download.status !== 'finished' && (
        <dl className="figures nerd">
          <SpeedFigures download={download} />
          <Figure
            name={t('Connections')}
            value={
              active && busy.length
                ? download.connections
                  ? t('{0}, your choice', busy.length)
                  : t('{0}, automatic', busy.length)
                : '–'
            }
          />
        </dl>
      )}
      <dl className="facts">
        <dt>{t('Link')}</dt>
        <dd>{download.url}</dd>
        <CommonFacts download={download} />
      </dl>
    </div>
  )
}
