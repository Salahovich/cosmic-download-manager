import { useSyncExternalStore } from 'react'
import { backend } from '../backend'

export const HISTORY_SECONDS = 60

// Lives outside the components, so that hiding the graph or opening another page does not lose it.
let history: number[] = Array(HISTORY_SECONDS).fill(0)
let speed = 0
const listeners = new Set<() => void>()

backend.onState(({ downloads }) => {
  speed = 0
  for (const download of downloads) speed += download.speed
})

setInterval(() => {
  if (speed === 0 && history.every((value) => value === 0)) return
  history = [...history.slice(1), speed]
  for (const listener of listeners) listener()
}, 1000)

function subscribe(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

/** The total speed for each of the last 60 seconds, oldest first. */
export const useSpeedHistory = (): number[] => useSyncExternalStore(subscribe, () => history)
