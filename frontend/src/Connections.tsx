import type { Download } from './backend/types'
import { averageOf, folderName, formatBytes, formatDuration, formatLimit, formatSpeed } from './format'
import { Figure } from './Figure'
import { archiveName, hostOf } from './links'
import { Strip } from './Strip'
import { isDone, scaleOf, shiftColor, shiftOf } from './shift'
import { TorrentDetails } from './TorrentDetails'

/** Everything about one download that only the curious want to know. */
export function Details({ download }: { download: Download }) {
  return download.torrent ? (
    <TorrentDetails download={download} torrent={download.torrent} />
  ) : (
    <Connections download={download} />
  )
}

function Connections({ download }: { download: Download }) {
  // Files from an archive are far apart, so most of their parts wait for a connection.
  const busy = download.parts
    .filter((part) => !isDone(part) && (!download.inside || part.speed > 0))
    .toSorted((a, b) => a.start - b.start)
  const scale = scaleOf(download.parts)
  const active = download.status === 'active'
  const average = averageOf(download)
  // The speed shown is smoothed, so in the first seconds it can stay below the average.
  const best = Math.max(download.peakSpeed, average)
  return (
    <div className="details">
      {download.status !== 'finished' && download.parts.length > 0 && <Strip download={download} />}
      {active && busy.length > 1 && (
        <>
          <ul className="connections">
            {busy.map((part, index) => (
              <li key={part.id}>
                <span className="swatch" style={{ background: shiftColor(shiftOf(part.speed, scale)) }} />
                <span>Connection {index + 1}</span>
                <span className="connection-speed">{formatSpeed(part.speed)}</span>
                <span className="connection-left">{formatBytes(part.length - part.received)} left</span>
              </li>
            ))}
          </ul>
          <div
            className="speed-scale"
            role="img"
            aria-label={`Colours go from blue, the fastest at ${formatSpeed(scale.fastest)}, to red, the slowest at ${formatSpeed(scale.slowest)}`}
          >
            <span>{formatSpeed(scale.fastest)}</span>
            <i />
            <span>{formatSpeed(scale.slowest)}</span>
          </div>
        </>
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
          <Figure name="Average speed" value={average ? formatSpeed(average) : '–'} />
          <Figure name="Best speed" value={best ? formatSpeed(best) : '–'} />
          <Figure name="Time so far" value={download.seconds >= 1 ? formatDuration(download.seconds) : '–'} />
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
        <dt>Saved in</dt>
        <dd title={download.folder}>{folderName(download.folder)}</dd>
        {download.speedLimit !== null && (
          <>
            <dt>Speed limit</dt>
            <dd>
              {download.speedLimit
                ? `${formatLimit(download.speedLimit)}, its own`
                : 'None, ignores the global limit'}
            </dd>
          </>
        )}
        {download.status === 'finished' && best > 0 && (
          <>
            <dt>Best speed</dt>
            <dd>{formatSpeed(best)}</dd>
          </>
        )}
      </dl>
    </div>
  )
}
