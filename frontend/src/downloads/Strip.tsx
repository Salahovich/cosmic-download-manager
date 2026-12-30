import type { Download } from '../backend/types'
import { isDone, mergeDone, scaleOf, shiftColor, shiftOf } from '../lib/shift'

/**
 * The file from its first byte to its last. Each connection fills its own
 * stretch, coloured by how its speed compares with the others.
 */
export function Strip({ download }: { download: Download }) {
  const { size, parts, status } = download
  const scale = scaleOf(parts)
  return (
    <div
      className="strip"
      role="img"
      aria-label="The parts of the file that each connection has fetched"
      data-status={status}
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
