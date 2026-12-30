import type { Part } from '../backend/types'

interface Props {
  parts: Part[]
  size?: number
  /** The stretch under the pointer. */
  lit?: Part
  colorOf: (part: Part) => string | undefined
}

/** The file as one line from its first byte to its last. Each connection fills its own stretch. */
export function Strip({ parts, size, lit, colorOf }: Props) {
  return (
    <div className="strip">
      {size
        ? parts.map((part) => (
            <span
              key={part.id}
              className="strip-part"
              data-lit={part.id === lit?.id || undefined}
              style={{
                insetInlineStart: `${(part.start / size) * 100}%`,
                width: `${(part.length / size) * 100}%`,
              }}
            >
              <span
                className="strip-fill"
                style={{ scale: `${part.received / part.length} 1`, background: colorOf(part) }}
              />
            </span>
          ))
        : null}
    </div>
  )
}
