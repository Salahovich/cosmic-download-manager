import type { Part } from '../backend/types'
import { formatBytes, formatSpeed } from '../lib/format'
import { type Scale, shiftColor, shiftOf } from '../lib/shift'
import { t } from '../lib/lang'

/** Every connection with its speed, to compare them. */
export function ConnectionList({ parts, scale }: { parts: Part[]; scale: Scale }) {
  return (
    <ul className="connections">
      {parts.map((part, index) => (
        <li key={part.id}>
          <span className="swatch" style={{ background: shiftColor(shiftOf(part.speed, scale)) }} />
          <span>{t('Connection {0}', index + 1)}</span>
          <span className="connection-speed">{formatSpeed(part.speed)}</span>
          <span className="connection-left">{t('{0} left', formatBytes(part.length - part.received))}</span>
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
      aria-label={t(
        'Colours go from blue, the fastest at {0}, to red, the slowest at {1}',
        formatSpeed(fastest),
        formatSpeed(slowest),
      )}
    >
      <span>{formatSpeed(fastest)}</span>
      <i />
      <span>{formatSpeed(slowest)}</span>
    </div>
  )
}
