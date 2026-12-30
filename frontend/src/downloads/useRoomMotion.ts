import { type RefObject, useLayoutEffect, useRef } from 'react'
import { MOVE, still } from '../lib/motion'

/** Lets the list and its toolbar glide when the speed card above them comes or goes. */
export function useRoomMotion(list: RefObject<HTMLElement | null>, speed: boolean): void {
  const last = useRef<{ speed: boolean; top: number }>(undefined)
  useLayoutEffect(() => {
    const scroller = list.current?.closest<HTMLElement>('.list')
    const before = last.current
    last.current = scroller ? { speed, top: scroller.offsetTop } : undefined
    if (!scroller || !before || before.speed === speed || still.matches) return
    const from = `translateY(${before.top - scroller.offsetTop}px)`
    for (const part of [scroller, scroller.previousElementSibling]) {
      part?.animate({ transform: [from, 'none'] }, MOVE)
    }
  })
}
