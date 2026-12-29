import { formatLimit, formatSpeed } from './format'
import { HISTORY_SECONDS } from './useSpeedHistory'

const WIDTH = 216
const HEIGHT = 36

interface Props {
  history: number[]
  speed: number
  limit: number
  onLimit: () => void
}

export function SpeedGraph({ history, speed, limit, onLimit }: Props) {
  const peak = Math.max(1, ...history)
  const points = history.map(
    (value, second) =>
      `${((second / (HISTORY_SECONDS - 1)) * WIDTH).toFixed(1)},${(HEIGHT - 1 - (value / peak) * (HEIGHT - 3)).toFixed(1)}`,
  )
  return (
    <div className="speed">
      <span className="speed-now">{speed ? formatSpeed(speed) : 'Idle'}</span>
      {limit > 0 && (
        <button className="speed-limit" title="Change the global speed limit" onClick={onLimit}>
          Limit {formatLimit(limit)}
        </button>
      )}
      <svg viewBox={`0 0 ${WIDTH} ${HEIGHT}`} preserveAspectRatio="none" aria-hidden>
        <polygon points={`0,${HEIGHT} ${points.join(' ')} ${WIDTH},${HEIGHT}`} />
        <polyline points={points.join(' ')} />
      </svg>
    </div>
  )
}
