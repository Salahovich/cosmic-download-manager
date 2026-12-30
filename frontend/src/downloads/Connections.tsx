import type { Download } from '../backend/types'
import { CommonFacts, Figure, SpeedFigures } from './facts'
import { archiveName, hostOf } from '../lib/links'
import { Parts } from './Parts'
import { isDone } from '../lib/shift'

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
          {download.inside.files} of {download.inside.all} files in the {archiveName(download.inside.format)}{' '}
          file on {hostOf(download.url)}. Only their part of it is downloaded.
        </p>
      )}
      {!download.resumable && download.status !== 'finished' && (
        <p className="note">
          {hostOf(download.url)} sends this file as one stream, so it uses one connection and starts again
          from the beginning if you pause it.
        </p>
      )}
      {download.status !== 'finished' && (
        <dl className="figures nerd">
          <SpeedFigures download={download} />
          <Figure
            name="Connections"
            value={
              active && busy.length
                ? `${busy.length}, ${download.connections ? 'your choice' : 'automatic'}`
                : '–'
            }
          />
        </dl>
      )}
      <dl className="facts">
        <dt>Link</dt>
        <dd>{download.url}</dd>
        <CommonFacts download={download} />
      </dl>
    </div>
  )
}
