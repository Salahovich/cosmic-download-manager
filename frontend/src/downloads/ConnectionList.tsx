import type { Part } from '../backend/types'
import { formatBytes, formatSpeed } from '../lib/format'
import { type Scale, shiftColor, shiftOf } from '../lib/shift'

/** Every connection with its speed, to compare them. */
export function ConnectionList({ parts, scale }: { parts: Part[]; scale: Scale }) {
  return (
    <ul className="connections">
      {parts.map((part, index) => (
        <li key={part.id}>
          <span className="swatch" style={{ background: shiftColor(shiftOf(part.speed, scale)) }} />
          <span>Connection {index + 1}</span>
          <span className="connection-speed">{formatSpeed(part.speed)}</span>
          <span className="connection-left">{formatBytes(part.length - part.received)} left</span>
        </li>
      ))}
    </ul>
  )
}

/** What the colours mean. */
export function SpeedScale({ scale: { slowest, fastest } }: { scale: Scale }) {
  return (
    <div
      className="speed-scale"
      role="img"
      aria-label={`Colours go from blue, the fastest at ${formatSpeed(fastest)}, to red, the slowest at ${formatSpeed(slowest)}`}
    >
      <span>{formatSpeed(fastest)}</span>
      <i />
      <span>{formatSpeed(slowest)}</span>
    </div>
  )
}
