import { X } from 'lucide-react'
import { formatLimit, formatSpeed } from './format'
import { HISTORY_SECONDS, useSpeedHistory } from './useSpeedHistory'

const WIDTH = 280
const HEIGHT = 60

interface Props {
  speed: number
  limit: number
  onLimit: () => void
  onHide: () => void
}

/** The speed of all downloads together, over the last minute. */
export function SpeedCard({ speed, limit, onLimit, onHide }: Props) {
  const history = useSpeedHistory()
  const peak = Math.max(1, speed, ...history)
  const points = history
    .map((value, second) => {
      const x = (second / (HISTORY_SECONDS - 1)) * WIDTH
      const y = HEIGHT - 1 - (value / peak) * (HEIGHT - 4)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')
  return (
    <section className="speed" aria-label="Total speed">
      <svg viewBox={`0 0 ${WIDTH} ${HEIGHT}`} preserveAspectRatio="none" aria-hidden>
        <defs>
          <linearGradient id="speed-fill" x2="0" y2="1">
            <stop offset="0" stopColor="var(--accent)" stopOpacity=".32" />
            <stop offset="1" stopColor="var(--accent)" stopOpacity="0" />
          </linearGradient>
        </defs>
        <polygon points={`0,${HEIGHT} ${points} ${WIDTH},${HEIGHT}`} />
        <polyline points={points} />
      </svg>
      <span className="speed-now">{speed ? formatSpeed(speed) : 'Idle'}</span>
      {limit > 0 ? (
        <button className="speed-note" title="Change the global speed limit" onClick={onLimit}>
          Limit {formatLimit(limit)}
        </button>
      ) : (
        <span className="speed-note">{peak > 1 ? `Best ${formatSpeed(peak)}` : 'Total speed'}</span>
      )}
      <button className="icon-button speed-hide" aria-label="Hide the speed" title="Hide" onClick={onHide}>
        <X size={14} />
      </button>
    </section>
  )
}
