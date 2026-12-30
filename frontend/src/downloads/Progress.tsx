import type { CSSProperties, ReactNode } from 'react'
import type { Download } from '../backend/types'
import { isChecking } from '../lib/checking'
import { progressOf } from '../lib/format'
import { useBatches } from './useBatches'
import { t } from '../lib/lang'

interface BarProps {
  label: string
  /** From 0 to 1, or undefined when nobody knows. */
  progress?: number
  active: boolean
}

/** Fills from left to right. A light runs through it while something arrives. */
export function Bar({ label, progress, active }: BarProps) {
  const shown = useBatches(progress, active)
  return (
    <div
      className="bar"
      role="progressbar"
      aria-label={label}
      aria-valuenow={progress === undefined ? undefined : Math.floor(progress * 100)}
      data-active={active || undefined}
      data-quick={shown.quick || undefined}
      data-full={progress === 1 || undefined}
      data-endless={(progress === undefined && active) || undefined}
      style={{ '--progress': shown.progress ?? 0 } as CSSProperties}
    >
      <span />
    </div>
  )
}

/** Whether something still arrives. */
const isMoving = (download: Download): boolean => download.status === 'active' && !isChecking(download)

/** How much of the file is there, with the percentage at the end. */
export function Progress({ download, onClick }: { download: Download; onClick?: () => void }) {
  const progress = progressOf(download)
  return (
    // The button above it does the same for the keyboard.
    <div className="progress" title={onClick && t('Show the details')} onClick={onClick}>
      <Bar label={t('Progress of {0}', download.name)} progress={progress} active={isMoving(download)} />
      <span className="percent">{progress === undefined ? '' : `${Math.floor(progress * 100)}%`}</span>
    </div>
  )
}

const RADIUS = 46

/** The same as a circle around what is in it. */
export function Ring({ download, children }: { download: Download; children: ReactNode }) {
  const progress = progressOf(download)
  const active = isMoving(download)
  const part = (progress ?? 0) * 100
  const shown = useBatches(progress, active)
  return (
    <div
      className="ring"
      role="progressbar"
      aria-label={t('Progress of {0}', download.name)}
      aria-valuenow={progress === undefined ? undefined : Math.floor(part)}
      data-active={active || undefined}
      data-endless={(progress === undefined && active) || undefined}
      data-quick={shown.quick || undefined}
      data-full={progress === 1 || undefined}
      data-done={download.status === 'finished' || undefined}
      style={{ '--goal': (shown.progress ?? 0) * 100 } as CSSProperties}
    >
      <svg viewBox="0 0 100 100" aria-hidden>
        <circle className="ring-track" cx="50" cy="50" r={RADIUS} />
        {/* Nothing yet would still draw a dot. */}
        {(part > 0 || (progress === undefined && download.received > 0)) && (
          <circle className="ring-fill" cx="50" cy="50" r={RADIUS} pathLength={100} />
        )}
      </svg>
      {active && part > 0 && (
        <span className="ring-light">
          <i />
        </span>
      )}
      {children}
    </div>
  )
}
