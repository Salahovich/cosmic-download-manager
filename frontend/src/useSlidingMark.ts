import { type RefObject, useLayoutEffect, useRef } from 'react'
import { MOVE, still } from './motion'

/** Lets the background of the current entry slide there from the one before. */
export function useSlidingMark(root: RefObject<HTMLElement | null>, current: string): void {
  const last = useRef<Element>(undefined)

  useLayoutEffect(() => {
    const entry = root.current?.querySelector('[aria-current], [aria-checked="true"]') ?? undefined
    const before = last.current
    last.current = entry
    if (!entry || !before?.isConnected || still.matches) return
    const [from, to] = [before.getBoundingClientRect(), entry.getBoundingClientRect()]
    const [x, y] = [from.x - to.x, from.y - to.y]
    if (!x && !y) return
    entry.animate(
      { transform: [`translate(${x}px, ${y}px)`, 'none'] },
      { ...MOVE, pseudoElement: '::before' },
    )
  }, [root, current])
}
