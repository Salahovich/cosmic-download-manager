import { Gauge, Turtle, Zap, type LucideIcon } from 'lucide-react'
import { useRef } from 'react'
import type { SpeedMode } from '../backend/types'
import { formatLimit } from '../lib/format'
import { t } from '../lib/lang'
import { useSlidingMark } from '../ui/useSlidingMark'

interface Props {
  mode: SpeedMode
  slowSpeed: number
  moderateSpeed: number
  onChange: (mode: SpeedMode) => void
}

const MODES: { id: SpeedMode; name: string; icon: LucideIcon }[] = [
  { id: 'slow', name: t('Slow'), icon: Turtle },
  { id: 'moderate', name: t('Moderate'), icon: Gauge },
  { id: 'unlimited', name: t('Unlimited'), icon: Zap },
]

/** Three-way bandwidth limit toggle in the sidebar, above Statistics and Settings. */
export function SpeedModeSwitch({ mode, slowSpeed, moderateSpeed, onChange }: Props) {
  const root = useRef<HTMLDivElement>(null)
  useSlidingMark(root, mode)
  return (
    <div ref={root} className="speed-modes" role="radiogroup" aria-label={t('Speed mode')}>
      {MODES.map(({ id, name, icon: Icon }) => {
        const hint =
          id === 'slow'
            ? t('Slow ({0})', formatLimit(slowSpeed))
            : id === 'moderate'
              ? t('Moderate ({0})', formatLimit(moderateSpeed))
              : t('Unlimited')
        return (
          <button
            key={id}
            type="button"
            role="radio"
            className="speed-mode"
            data-mode={id}
            aria-checked={id === mode}
            aria-label={name}
            title={hint}
            onClick={() => id !== mode && onChange(id)}
          >
            <Icon size={15} aria-hidden />
            <span className="speed-mode-label">{name}</span>
          </button>
        )
      })}
    </div>
  )
}
