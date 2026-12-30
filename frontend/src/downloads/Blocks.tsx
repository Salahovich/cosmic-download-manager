import { memo, type RefObject, useEffect, useState } from 'react'
import type { Part } from '../backend/types'
import { blocksOf } from '../lib/blocks'

/** As high as in details.css, where the room for them is kept before they are drawn. */
export const ROWS = 6
/** A block with the space after it, at least. In pixels. */
const STEP = 16

/** How many blocks are next to each other in this width. 0 until it is known. */
export function useColumns(box: RefObject<HTMLElement | null>, active: boolean): number {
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

interface Props {
  /** In the order of the file. */
  parts: Part[]
  size: number
  columns: number
  /** The stretch under the pointer. */
  lit?: Part
  colorOf: (part: Part) => string | undefined
}

/** The file as equal blocks, line by line from its first byte to its last. */
export function Blocks({ parts, size, columns, lit, colorOf }: Props) {
  return (
    <div className="blocks" style={{ gridTemplateColumns: `repeat(${columns}, 1fr)` }}>
      {blocksOf(parts, size, columns * ROWS).map(({ part, filled }, index) => (
        <Square
          key={index}
          filled={filled}
          color={part && colorOf(part)}
          lit={lit !== undefined && part?.id === lit.id}
        />
      ))}
    </div>
  )
}

/** Hundreds of them get the news four times a second, and only a few have changed. */
const Square = memo(function Square(props: { filled: number; color?: string; lit: boolean }) {
  const { filled, color = 'var(--landed)', lit } = props
  return (
    <span
      data-lit={lit || undefined}
      style={
        filled
          ? { background: `linear-gradient(90deg, ${color} ${filled * 100}%, var(--track) 0)` }
          : undefined
      }
    />
  )
})
