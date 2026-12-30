import { useLayoutEffect, useState } from 'react'
import { lightUp } from './lightUp'

const lineOf = (id: string): HTMLElement | null => document.querySelector(`[data-id="${id}"]`)

/** Goes to downloads that were just added, and to one that somebody wants to see. */
export function useFollow(
  turnTo: (id: string) => boolean,
  fresh: string[],
  revealed: { id: string } | undefined,
): void {
  // New downloads join the end of the queue, which may be out of sight or on another page.
  const [seen, setSeen] = useState(fresh)
  if (seen !== fresh) {
    setSeen(fresh)
    if (fresh[0]) turnTo(fresh[0])
  }
  useLayoutEffect(() => {
    for (const id of [fresh.at(-1), fresh[0]]) if (id) lineOf(id)?.scrollIntoView({ block: 'nearest' })
  }, [fresh])

  // It may only be in the list a moment later, when its group or section has opened.
  const [found, setFound] = useState<typeof revealed>()
  if (revealed && found !== revealed && turnTo(revealed.id)) setFound(revealed)
  useLayoutEffect(() => {
    if (found) lightUp(lineOf(found.id))
  }, [found])
}
