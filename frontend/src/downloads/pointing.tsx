import { type PointerEvent, type RefObject, useState } from 'react'
import { ROWS } from './Blocks'
import { rtl } from '../lib/lang'

/** A place in a picture, from 0 to 1 each way. The first 0 is where a line of text begins. */
interface Place {
  x: number
  y: number
}

/** Where the pointer is in a picture, and what the picture needs for that. */
export function usePointer(picture: RefObject<HTMLElement | null>) {
  const [place, setPlace] = useState<Place>()
  const onPointerMove = ({ clientX, clientY }: PointerEvent): void => {
    const box = picture.current!.getBoundingClientRect()
    const x = (clientX - box.x) / box.width
    setPlace({ x: within(rtl ? 1 - x : x), y: within((clientY - box.y) / box.height) })
  }
  return { place, handlers: { onPointerMove, onPointerLeave: () => setPlace(undefined) } }
}

/** So that the last pixel still belongs to the last block. */
const within = (place: number): number => Math.min(Math.max(place, 0), 0.9999)

/** The number of the block at this place. */
export const blockAt = ({ x, y }: Place, columns: number): number =>
  Math.floor(y * ROWS) * columns + Math.floor(x * columns)

interface TipProps {
  place: Place
  /** False for a picture that has no room above it. */
  above: boolean
  title: string
  lines: string[]
}

/** What is under the pointer, on the side of it with more room. */
export function PartTip({ place: { x, y }, above, title, lines }: TipProps) {
  return (
    <div
      className="chart-tip part-tip"
      data-left={x > 0.5 || undefined}
      data-above={(above && y >= 0.5) || undefined}
      style={{ insetInlineStart: `${x * 100}%`, top: `${y * 100}%` }}
    >
      <strong>{title}</strong>
      {lines.map((line) => (
        <span key={line}>{line}</span>
      ))}
    </div>
  )
}
