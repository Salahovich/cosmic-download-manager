import { type RefObject, useEffect, useRef } from 'react'
import type { Status } from '../backend/types'
import { SETTLE, still } from '../lib/motion'

/** Celebrates a little when a download is complete: a short glow, and a jump of its icon. */
export function useFinishMotion(item: RefObject<HTMLElement | null>, status: Status): void {
  const last = useRef(status)
  useEffect(() => {
    const before = last.current
    last.current = status
    if (status !== 'finished' || before === 'finished' || still.matches || !item.current) return
    item.current.animate(
      { boxShadow: ['inset 0 0 0 100vmax var(--accent-wash)', 'inset 0 0 0 100vmax transparent'] },
      { duration: 1100, easing: 'ease-out' },
    )
    item.current.querySelector('[data-icon]')?.animate({ scale: [0.8, 1] }, SETTLE)
  }, [item, status])
}
