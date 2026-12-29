import { useLayoutEffect, useRef } from 'react'
import type { Download } from './backend/types'
import { Connections } from './Connections'
import { MOVE, still } from './motion'

interface Props {
  download: Download
  /** False while it closes. */
  open: boolean
  onGone: () => void
}

/** What a row shows when it opens. It is uncovered and covered by the rows below, which move as fast. */
export function RowDetails({ download, open, onGone }: Props) {
  const frame = useRef<HTMLDivElement>(null)
  const inner = useRef<HTMLDivElement>(null)

  useLayoutEffect(() => {
    if (still.matches) return open ? undefined : onGone()
    const height = frame.current!.offsetHeight
    const [from, to] = open ? [height, 0] : [0, height]
    // The frame moves up and its content as much down, so only the lower edge seems to move.
    const options = { ...MOVE, fill: open ? 'none' : 'forwards' } as const
    const moves = [
      frame.current!.animate({ transform: [`translateY(${-from}px)`, `translateY(${-to}px)`] }, options),
      inner.current!.animate({ transform: [`translateY(${from}px)`, `translateY(${to}px)`] }, options),
    ]
    const timer = open ? undefined : setTimeout(onGone, MOVE.duration)
    return () => {
      clearTimeout(timer)
      for (const move of moves) move.cancel()
    }
  }, [open, onGone])

  return (
    <div ref={frame} className="row-details" data-closing={!open || undefined} inert={!open}>
      <div ref={inner}>
        <Connections download={download} />
      </div>
    </div>
  )
}
