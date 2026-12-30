import { useRef } from 'react'

/** Returns the same array as before while its items are the same, so that work on it can be kept. */
export function useStable<Item>(items: Item[]): Item[] {
  const last = useRef(items)
  const same = last.current.length === items.length && last.current.every((item, at) => item === items[at])
  if (!same) last.current = items
  return last.current
}
