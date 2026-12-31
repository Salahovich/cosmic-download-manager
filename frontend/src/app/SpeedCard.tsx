import { X } from 'lucide-react'
import { useLayoutEffect, useRef } from 'react'
import type { SpeedMode } from '../backend/types'
import { formatLimit, formatSpeed } from '../lib/format'
import { MOVE, still } from '../lib/motion'
import { HISTORY_SECONDS, useSpeedHistory } from './useSpeedHistory'
import { t } from '../lib/lang'

const WIDTH = 580
const HEIGHT = 60
/** The oldest second is outside on the left, so that there is something to move in. */
const STEP = WIDTH / (HISTORY_SECONDS - 2)

interface Props {
  speed: number
  mode: SpeedMode
  limit: number
  onLimit: () => void
  onHide: () => void
}

/** The speed of all downloads together, over the last minute. */
export function SpeedCard({ speed, mode, limit, onLimit, onHide }: Props) {
  const history = useSpeedHistory()
  const peak = Math.max(1, speed, ...history)
  const points = history
    .map((value, second) => {
      const y = HEIGHT - 1 - (value / peak) * (HEIGHT - 6)
      return `${((second - 1) * STEP).toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')

  const graph = useRef<SVGSVGElement>(null)
  const last = useRef({ history, peak })
  useLayoutEffect(() => {
    const before = last.current
    last.current = { history, peak }
    if (still.matches || !graph.current) return
    // Every second the graph is one step further, and it glides there until the next one.
    if (before.history !== history) {
      const from = `translateX(${(STEP / WIDTH) * 100}%)`
      graph.current.animate({ transform: [from, 'none'] }, { duration: 1000 })
    }
    if (before.peak !== peak && before.peak > 1) {
      graph.current.animate({ scale: [`1 ${peak / before.peak}`, '1 1'] }, MOVE)
    }
  }, [history, peak])

  return (
    <section className="speed" aria-label={t('Total speed')}>
      <div className="speed-text">
        <span className="speed-now">{speed ? formatSpeed(speed) : t('Idle')}</span>
        {limit > 0 ? (
          <button className="speed-note" title={t('Change the global speed limit')} onClick={onLimit}>
            {mode === 'slow' ? t('Slow · {0}', formatLimit(limit)) : t('Moderate · {0}', formatLimit(limit))}
          </button>
        ) : (
          <span className="speed-note">{peak > 1 ? t('Best {0}', formatSpeed(peak)) : t('Total speed')}</span>
        )}
      </div>
      <div className="speed-graph">
        <svg ref={graph} viewBox={`0 0 ${WIDTH} ${HEIGHT}`} preserveAspectRatio="none" aria-hidden>
          <polygon points={`${-STEP},${HEIGHT} ${points} ${WIDTH},${HEIGHT}`} />
          <polyline points={points} />
        </svg>
      </div>
      <button
        className="icon-button speed-hide"
        aria-label={t('Hide the speed')}
        title={t('Hide')}
        onClick={onHide}
      >
        <X size={14} />
      </button>
    </section>
  )
}
