import type { Download } from './backend/types'
import { progressOf } from './format'

/** How much of the file is there, from left to right, with the percentage at the end. */
export function Progress({ download, onClick }: { download: Download; onClick: () => void }) {
  const progress = progressOf(download)
  const percent = progress === undefined ? undefined : Math.floor(progress * 100)
  return (
    // The button above it does the same for the keyboard.
    <div className="progress" title="Show the connections" onClick={onClick}>
      <div
        className="bar"
        role="progressbar"
        aria-label={`Progress of ${download.name}`}
        aria-valuenow={percent}
        data-endless={(progress === undefined && download.status === 'active') || undefined}
      >
        <span style={{ scale: `${progress ?? 0} 1` }} />
      </div>
      <span className="percent">{percent === undefined ? '' : `${percent}%`}</span>
    </div>
  )
}
