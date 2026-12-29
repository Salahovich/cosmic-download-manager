import type { CSSProperties, ReactNode } from 'react'
import type { Download } from './backend/types'
import { progressOf } from './format'

interface BarProps {
  label: string
  /** From 0 to 1, or undefined when nobody knows. */
  progress?: number
  active: boolean
}

/** Fills from left to right. A light runs through it while something arrives. */
export function Bar({ label, progress, active }: BarProps) {
  return (
    <div
      className="bar"
      role="progressbar"
      aria-label={label}
      aria-valuenow={progress === undefined ? undefined : Math.floor(progress * 100)}
      data-active={active || undefined}
      data-endless={(progress === undefined && active) || undefined}
      style={{ '--progress': progress ?? 0 } as CSSProperties}
    >
      <span />
    </div>
  )
}

/** How much of the file is there, with the percentage at the end. */
export function Progress({ download, onClick }: { download: Download; onClick?: () => void }) {
  const progress = progressOf(download)
  return (
    // The button above it does the same for the keyboard.
    <div className="progress" title={onClick && 'Show the connections'} onClick={onClick}>
      <Bar label={`Progress of ${download.name}`} progress={progress} active={download.status === 'active'} />
      <span className="percent">{progress === undefined ? '' : `${Math.floor(progress * 100)}%`}</span>
    </div>
  )
}

const RADIUS = 46

/** The same as a circle around what is in it. */
export function Ring({ download, children }: { download: Download; children: ReactNode }) {
  const progress = progressOf(download)
  const active = download.status === 'active'
  const part = (progress ?? 0) * 100
  return (
    <div
      className="ring"
      role="progressbar"
      aria-label={`Progress of ${download.name}`}
      aria-valuenow={progress === undefined ? undefined : Math.floor(part)}
      data-active={active || undefined}
      data-endless={(progress === undefined && active) || undefined}
      data-done={download.status === 'finished' || undefined}
      style={{ '--part': part } as CSSProperties}
    >
      <svg viewBox="0 0 100 100" aria-hidden>
        <circle className="ring-track" cx="50" cy="50" r={RADIUS} />
        {/* Nothing yet would still draw a dot. */}
        {(part > 0 || (progress === undefined && download.received > 0)) && (
          <circle
            className="ring-fill"
            cx="50"
            cy="50"
            r={RADIUS}
            pathLength={100}
            strokeDasharray={progress === undefined ? '22 78' : `${part} 100`}
          />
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
