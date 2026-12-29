import type { Download } from './backend/types'
import { progressOf } from './format'
import { isDone, mergeDone, scaleOf, shiftColor, shiftOf } from './shift'

/**
 * The file from its first byte to its last. Each connection fills its own
 * stretch, coloured by how its speed compares with the others.
 */
export function Strip({ download }: { download: Download }) {
  const { size, parts, status } = download
  const progress = progressOf(download)
  const scale = scaleOf(parts)
  return (
    <div
      className="strip"
      role="progressbar"
      aria-label={`Progress of ${download.name}`}
      aria-valuenow={progress === undefined ? undefined : Math.floor(progress * 100)}
      data-status={status}
      data-endless={(progress === undefined && status === 'active') || undefined}
    >
      {size
        ? mergeDone(parts).map((part) => (
            <span
              key={part.id}
              className="strip-part"
              style={{
                left: `${(part.start / size) * 100}%`,
                width: `${(part.length / size) * 100}%`,
              }}
            >
              <span
                className="strip-fill"
                data-done={isDone(part) || undefined}
                style={{
                  scale: `${part.received / part.length} 1`,
                  ...(status === 'active' &&
                    !isDone(part) && { background: shiftColor(shiftOf(part.speed, scale)) }),
                }}
              />
            </span>
          ))
        : null}
    </div>
  )
}
