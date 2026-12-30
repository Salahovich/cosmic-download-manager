import { memo, type RefObject, useEffect, useState } from 'react'

/** As high as in details.css, where the room for them is kept before they are drawn. */
export const ROWS = 6
/** A block with the space after it, at least. In pixels. */
const STEP = 16

/** How many blocks are next to each other in this width. 0 until it is known. */
export function useColumns(box: RefObject<HTMLElement | null>, active = true): number {
  const [columns, setColumns] = useState(0)
  useEffect(() => {
    if (!active) return
    const observer = new ResizeObserver(([entry]) =>
      setColumns(Math.max(1, Math.floor(entry!.contentRect.width / STEP))),
    )
    observer.observe(box.current!)
    return () => observer.disconnect()
  }, [box, active])
  return columns
}

/** The same for blocks that are there. A tiny torrent has fewer bytes than there is room for. */
export const columnsOf = (blocks: number): number => Math.ceil(blocks / ROWS)

export interface Square {
  /** How much of it is there, from 0 to 1. */
  filled: number
  color?: string
  /** Whether it belongs to what is under the pointer. */
  lit: boolean
  /** Something about it while it is not full. The styles know them. */
  state?: 'skipped' | 'nobody'
}

/** A whole as equal blocks, line by line from its first byte to its last. */
export const Blocks = ({ squares }: { squares: Square[] }) => (
  <div className="blocks" style={{ gridTemplateColumns: `repeat(${columnsOf(squares.length)}, 1fr)` }}>
    {squares.map((square, index) => (
      <Block key={index} {...square} />
    ))}
  </div>
)

/** Hundreds of them get the news several times a second, and only a few have changed. */
const Block = memo(function Block({ filled, color = 'var(--landed)', lit, state }: Square) {
  return (
    <span
      data-lit={lit || undefined}
      data-state={state}
      style={
        filled
          ? {
              background: `linear-gradient(var(--onward), ${color} ${filled * 100}%, var(--rest, var(--track)) 0)`,
            }
          : undefined
      }
    />
  )
})
