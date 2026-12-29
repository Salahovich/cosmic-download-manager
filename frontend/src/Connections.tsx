import type { Download } from './backend/types'
import { formatBytes, formatDuration, formatLimit, formatSpeed } from './format'
import { hostOf } from './links'
import { isDone, scaleOf, shiftColor, shiftOf } from './shift'

export function Connections({ download }: { download: Download }) {
  const busy = download.parts.filter((part) => !isDone(part)).toSorted((a, b) => a.start - b.start)
  const scale = scaleOf(download.parts)
  const active = download.status === 'active'
  return (
    <div className="details">
      {active && busy.length > 1 && (
        <>
          <ul className="connections">
            {busy.map((part, index) => (
              <li key={part.id}>
                <span
                  className="swatch"
                  style={{ background: shiftColor(shiftOf(part.speed, scale)) }}
                />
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
      {!download.resumable && download.status !== 'finished' && (
        <p className="note">
          {hostOf(download.url)} sends this file as one stream, so it uses one connection and starts
          again from the beginning if you pause it.
        </p>
      )}
      <dl className="facts">
        <dt>Link</dt>
        <dd>{download.url}</dd>
        <dt>Saved in</dt>
        <dd>{download.folder}</dd>
        {download.speedLimit !== null && (
          <>
            <dt>Speed limit</dt>
            <dd>{download.speedLimit ? `${formatLimit(download.speedLimit)}, its own` : 'None, ignores the global limit'}</dd>
          </>
        )}
        {download.status === 'finished' && download.seconds > 0 && (
          <>
            <dt>Took</dt>
            <dd>{formatDuration(download.seconds)}</dd>
            <dt>Speed</dt>
            <dd>
              {formatSpeed(download.received / download.seconds)} on average, {formatSpeed(download.peakSpeed)} at
              best
            </dd>
          </>
        )}
      </dl>
    </div>
  )
}
