import { type RefObject, useEffect, useRef, useState } from 'react'
import type { Download } from '../backend/types'
import { isComplete } from '../lib/checking'

/** How long a full bar stays before the window says that the file is there. In milliseconds. */
const LANDING = 650

/**
 * The download, but one that has just finished first shows a bar that fills up
 * to its end. While the window is away nobody watches that, so it is left out.
 */
export function useLanding(download: Download | undefined, away: RefObject<boolean>): Download | undefined {
  const last = useRef(download)
  const [landed, setLanded] = useState(true)
  const before = last.current
  const lands =
    download !== undefined &&
    isComplete(download) &&
    before?.status === 'active' &&
    !isComplete(before) &&
    !(landed && away.current)
  if (!lands) last.current = download
  else if (landed) setLanded(false)

  useEffect(() => {
    if (landed) return
    const timer = setTimeout(() => {
      last.current = undefined
      setLanded(true)
    }, LANDING)
    return () => clearTimeout(timer)
  }, [landed])

  return lands
    ? { ...last.current!, received: download.size ?? download.received, size: download.size }
    : download
}
