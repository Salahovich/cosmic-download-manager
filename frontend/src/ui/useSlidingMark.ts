import { type RefObject, useLayoutEffect, useRef } from 'react'
import { ENTER, MOVE, still } from '../lib/motion'

/**
 * Lets the background of the current entry slide there from the one before.
 * It stays inside a part with data-marks, and fades in when it comes from another one.
 */
export function useSlidingMark(root: RefObject<HTMLElement | null>, current: string): void {
  const last = useRef<Element>(undefined)

  useLayoutEffect(() => {
    const entry = root.current?.querySelector('[aria-current], [aria-checked="true"]') ?? undefined
    const before = last.current
    last.current = entry
    if (!entry || !before?.isConnected || entry === before || still.matches) return
    if (before.closest('[data-marks]') !== entry.closest('[data-marks]')) {
      entry.animate({ opacity: [0, 1] }, { ...ENTER, pseudoElement: '::before' })
      return
    }
    const [from, to] = [before.getBoundingClientRect(), entry.getBoundingClientRect()]
    const [x, y] = [from.x - to.x, from.y - to.y]
    const sx = to.width ? from.width / to.width : 1
    const sy = to.height ? from.height / to.height : 1
    if (!x && !y && Math.abs(sx - 1) < 0.01 && Math.abs(sy - 1) < 0.01) return
    entry.animate(
      {
        transformOrigin: ['top left', 'top left'],
        transform: [`translate(${x}px, ${y}px) scale(${sx}, ${sy})`, 'none'],
      },
      { ...MOVE, pseudoElement: '::before' },
    )
  }, [root, current])
}
