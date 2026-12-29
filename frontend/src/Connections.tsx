import type { Download } from './backend/types'
import { formatBytes, formatDuration, formatLimit, formatSpeed } from './format'
import { hostOf } from './links'
import { Strip } from './Strip'
import { isDone, scaleOf, shiftColor, shiftOf } from './shift'

/** Everything about one download that only the curious want to know. */
export function Connections({ download }: { download: Download }) {
  const busy = download.parts.filter((part) => !isDone(part)).toSorted((a, b) => a.start - b.start)
  const scale = scaleOf(download.parts)
  const active = download.status === 'active'
  const average = download.seconds > 0 ? download.received / download.seconds : 0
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
        <dd>{download.folder}</dd>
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
        {download.status === 'finished' && download.seconds > 0 && (
          <>
            <dt>Took</dt>
            <dd>{formatDuration(download.seconds)}</dd>
            <dt>Speed</dt>
            <dd>
              {formatSpeed(average)} on average, {formatSpeed(best)} at best
            </dd>
          </>
        )}
      </dl>
    </div>
  )
}

const Figure = ({ name, value }: { name: string; value: string }) => (
  <div>
    <dt>{name}</dt>
    <dd>{value}</dd>
  </div>
)
