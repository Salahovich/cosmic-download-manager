import { useLayoutEffect, useRef, useState } from 'react'
import { still } from '../lib/motion'

/** How long one batch takes. The transitions of bars and rings in styles.css are as long. In milliseconds. */
const BATCH = 600
/** The same for a quick one. */
const QUICK = 240
/** While there is nothing to show, it looks again after this time, so that the first bytes do not wait. */
const AGAIN = 60
/** Less than this is not worth a move, and waits for the next batch. */
const LEAST = 0.002
/** Being this far behind the percentage looks wrong, so the bar catches up at once. */
const BEHIND = 0.03

interface Shown {
  progress: number | undefined
  /** Whether it goes there without the slow start. */
  quick: boolean
}

/**
 * What a bar shows of a download that is on its way. The real progress changes
 * four times a second. The bar takes it in batches: each move starts slowly,
 * rushes, and ends softly where the download will be by then. The first one, and
 * one after the bar has fallen behind, is quick instead.
 */
export function useBatches(progress: number | undefined, active: boolean): Shown {
  const [shown, setShown] = useState({ progress: progress ?? 0, quick: true })
  const real = useRef(0)
  real.current = progress ?? 0
  const going = active && progress !== undefined && progress < 1

  useLayoutEffect(() => {
    if (!going) return
    let last = { at: real.current, time: performance.now() }
    let at = last.at
    setShown({ progress: at, quick: true })
    let timer = setTimeout(next, AGAIN)
    function next(): void {
      const now = { at: real.current, time: performance.now() }
      if (now.at === last.at) {
        timer = setTimeout(next, AGAIN)
        return
      }
      // Timers of a hidden window are late, so the time that has really passed counts.
      const speed = Math.max(0, now.at - last.at) / (now.time - last.time)
      last = now
      const quick = Math.abs(now.at - at) > BEHIND
      const time = quick ? QUICK : BATCH
      const aim = Math.min(now.at + speed * time, 0.995)
      // It only goes back when the download has begun again.
      if (aim - at >= LEAST || now.at < at - 0.1) {
        at = aim
        setShown({ progress: at, quick })
      }
      timer = setTimeout(next, time)
    }
    return () => clearTimeout(timer)
  }, [going])

  return going && !still.matches ? shown : { progress, quick: false }
}
